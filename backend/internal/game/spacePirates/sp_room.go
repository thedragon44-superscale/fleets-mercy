package spacePirates

import (
	crand "crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"math"
	"math/rand"
	"net/http"
	"sync"
	"time"

	"space-tactics-server/internal/auth"
	"space-tactics-server/internal/db"
	"space-tactics-server/internal/game/envphysics"
	SpacePirates "space-tactics-server/internal/generated/SpacePirates"
	"space-tactics-server/internal/models"

	"github.com/gorilla/websocket"
)

const (
	spGameMode          = "space_pirates"
	defaultTableID      = "sp-table-1"
	payoutEventTTLTicks = 12 // ~200ms at 60Hz; clients deduplicate by event_id
	clientSendQueueSize = 1
)

var spUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// --- THREAD-SAFE ROOM MANAGER ---

var (
	roomsMu               sync.Mutex
	activeRooms           = make(map[string]*SpacePiratesRoom)
	ErrRoomHasSeatedPlayers = errors.New("cannot reset room while players are seated without force=true")

	// Leaf-level global seat & DB-flush registry (never acquires roomsMu or r.mu while held)
	seatRegistryMu   sync.Mutex
	seatedPlayers    = make(map[int]string)      // playerID -> tableID currently seated/reserving
	playerPendingDB  = make(map[int]int)         // playerID -> in-flight async DB ops count
	playerDBFlushChs = make(map[int]chan struct{}) // closed when playerPendingDB[playerID] returns to 0
)

func claimGlobalPlayerSeat(playerID int, tableID string) bool {
	if playerID <= 0 {
		return false
	}
	seatRegistryMu.Lock()
	defer seatRegistryMu.Unlock()
	if _, exists := seatedPlayers[playerID]; exists {
		return false
	}
	seatedPlayers[playerID] = tableID
	return true
}

func releaseGlobalPlayerSeat(playerID int, tableID string) {
	if playerID <= 0 {
		return
	}
	seatRegistryMu.Lock()
	if cur, ok := seatedPlayers[playerID]; ok && cur == tableID {
		delete(seatedPlayers, playerID)
	}
	seatRegistryMu.Unlock()
}

func trackPlayerDBOp(playerID int) {
	if playerID <= 0 {
		return
	}
	seatRegistryMu.Lock()
	playerPendingDB[playerID]++
	if _, ok := playerDBFlushChs[playerID]; !ok {
		playerDBFlushChs[playerID] = make(chan struct{})
	}
	seatRegistryMu.Unlock()
}

func finishPlayerDBOp(playerID int) {
	if playerID <= 0 {
		return
	}
	seatRegistryMu.Lock()
	if n := playerPendingDB[playerID]; n > 1 {
		playerPendingDB[playerID] = n - 1
	} else {
		delete(playerPendingDB, playerID)
		if ch, ok := playerDBFlushChs[playerID]; ok {
			close(ch)
			delete(playerDBFlushChs, playerID)
		}
	}
	seatRegistryMu.Unlock()
}

// waitForPlayerDBFlush waits outside all room locks until any prior async wallet writes for playerID
// finish committing to PostgreSQL so rapid disconnect -> reconnect never reads a stale wallet balance.
func waitForPlayerDBFlush(playerID int, timeout time.Duration) {
	if playerID <= 0 {
		return
	}
	seatRegistryMu.Lock()
	ch, pending := playerDBFlushChs[playerID]
	seatRegistryMu.Unlock()
	if !pending || ch == nil {
		return
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-ch:
	case <-timer.C:
	}
}

// GetOrCreateRoom returns the live SpacePiratesRoom for tableID, spawning and starting it on first access.
func GetOrCreateRoom(tableID string) *SpacePiratesRoom {
	if tableID == "" {
		tableID = defaultTableID
	}

	roomsMu.Lock()
	defer roomsMu.Unlock()

	if room, ok := activeRooms[tableID]; ok {
		return room
	}

	room := NewSpacePiratesRoom(tableID)
	go room.Run()
	activeRooms[tableID] = room
	log.Printf("🏴‍☠️ Spawned Space Pirates room for table %q", tableID)
	return room
}

// GetActiveRoomConfig returns the frozen startup config snapshot of an already-live table, if running.
func GetActiveRoomConfig(tableID string) (models.SPConfigSnapshot, bool) {
	if tableID == "" {
		tableID = defaultTableID
	}
	roomsMu.Lock()
	room, ok := activeRooms[tableID]
	roomsMu.Unlock()
	if !ok || room == nil {
		return models.SPConfigSnapshot{}, false
	}
	return room.config, true
}

// GetLiveRoomsSummary returns a thread-safe snapshot of all active Space Pirates tables for Casino Admin analytics.
func GetLiveRoomsSummary() []models.SPLiveRoomSummary {
	roomsMu.Lock()
	rooms := make([]*SpacePiratesRoom, 0, len(activeRooms))
	for _, r := range activeRooms {
		rooms = append(rooms, r)
	}
	roomsMu.Unlock()

	out := make([]models.SPLiveRoomSummary, 0, len(rooms))
	for _, r := range rooms {
		r.mu.Lock()
		seats := make([]models.SPLiveSeatSummary, 0, MaxSeats)
		for i := 0; i < MaxSeats; i++ {
			s := r.seats[i]
			if !s.Occupied {
				continue
			}
			seats = append(seats, models.SPLiveSeatSummary{
				SeatIndex:         s.SeatIndex,
				PlayerID:          s.PlayerID,
				Username:          s.Username,
				ActiveMultiplier:  s.ActiveMultiplier,
				BalanceCents:      s.BalanceCents,
				TotalWageredCents: s.TotalWagered,
				TotalWonCents:     s.TotalWon,
				UnitsDeployed:     s.UnitsDeployed,
			})
		}
		out = append(out, models.SPLiveRoomSummary{
			TableID:                 r.tableID,
			ConnectedClients:        len(r.clients),
			OccupiedSeats:           len(seats),
			ActiveUnits:             len(r.units),
			BossActive:              r.bossActive,
			BossMeterCurrentCents:   r.bossMeterCurrentCents,
			BossMeterThresholdCents: r.config.Ruleset.BossWagerThresholdCents,
			TargetRTPBps:            r.config.Ruleset.TargetRTPBps,
			Seats:                   seats,
		})
		r.mu.Unlock()
	}
	return out
}

// ResetRoom shuts down a running Space Pirates room so the next connection spawns a fresh room
// with the latest SPCache snapshot. Refuses to disrupt seated players unless force is true.
func ResetRoom(tableID string, force bool) (occupiedSeats int, wasRunning bool, err error) {
	if tableID == "" {
		tableID = defaultTableID
	}
	if tableID != defaultTableID {
		return 0, false, db.ErrTableNotFound
	}

	roomsMu.Lock()
	room, ok := activeRooms[tableID]
	if !ok || room == nil {
		roomsMu.Unlock()
		return 0, false, nil
	}

	room.mu.Lock()
	for i := 0; i < MaxSeats; i++ {
		if room.seats[i].Occupied || room.seatReserved[i] {
			occupiedSeats++
		}
	}
	if occupiedSeats > 0 && !force {
		room.mu.Unlock()
		roomsMu.Unlock()
		return occupiedSeats, true, ErrRoomHasSeatedPlayers
	}

	delete(activeRooms, tableID)

	for i := 0; i < MaxSeats; i++ {
		if room.seats[i].Occupied {
			room.vacateSeatLocked(int8(i), "admin_room_reset")
		}
	}

	clients := make([]*spClient, 0, len(room.clients))
	for c := range room.clients {
		clients = append(clients, c)
		delete(room.clients, c)
	}

	room.stopped = true
	room.stopOnce.Do(func() {
		if room.stopCh != nil {
			close(room.stopCh)
		}
	})
	room.mu.Unlock()
	roomsMu.Unlock()

	for _, c := range clients {
		c.closeSend()
		if c.conn != nil {
			_ = c.conn.Close()
		}
	}

	log.Printf("🔄 SpacePirates[%s] room reset by admin (force=%v, vacatedSeats=%d)", tableID, force, occupiedSeats)
	return occupiedSeats, true, nil
}

// HandleTableWS upgrades incoming WebSocket connections for /ws/casino/space-pirates?tableId=<id>.
func HandleTableWS(w http.ResponseWriter, req *http.Request) {
	tableID := req.URL.Query().Get("tableId")
	if tableID == "" {
		tableID = defaultTableID
	}
	if tableID != defaultTableID {
		http.Error(w, "Space Pirates table not found", http.StatusNotFound)
		return
	}
	room := GetOrCreateRoom(tableID)
	room.HandleWS(w, req)
}

// --- INTERNAL TYPES ---

type spClient struct {
	conn         *websocket.Conn
	authPlayerID int // Verified via signed session token on WS upgrade (0 = read-only spectator)
	mu           sync.Mutex
	send         chan []byte
	closed       bool
}

// enqueue delivers payload using head-drop (latest-frame-wins) semantics so slow LAN links
// never build up stale frames and concurrent closeSend() can never panic on a closed channel.
func (c *spClient) enqueue(payload []byte) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	select {
	case c.send <- payload:
	default:
		select {
		case <-c.send:
		default:
		}
		select {
		case c.send <- payload:
		default:
		}
	}
	c.mu.Unlock()
}

func (c *spClient) closeSend() {
	c.mu.Lock()
	if !c.closed {
		c.closed = true
		close(c.send)
	}
	c.mu.Unlock()
}

func (c *spClient) writePump() {
	defer c.conn.Close()
	for payload := range c.send {
		_ = c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if err := c.conn.WriteMessage(websocket.BinaryMessage, payload); err != nil {
			return
		}
	}
}

type dbOpKind uint8

const (
	dbOpAdjustWallet dbOpKind = iota + 1
	dbOpCloseSession
)

type dbWriteOp struct {
	kind               dbOpKind
	seatIndex          int8
	sessionID          int64
	playerID           int
	deltaCents         int64
	entryType          string
	note               string
	spawnedUnitID      string
	endingBalanceCents int64
	totalWageredCents  int64
	totalWonCents      int64
	unitsDeployed      int
	unitsForfeited     int
}

type timedPayoutEvent struct {
	event    PayoutEvent
	ttlTicks int
}

// SpacePiratesRoom is the authoritative 60Hz game server for one Space Pirates casino table.
// Its configuration snapshot (ruleset, units, resources, house squads, env pool) is frozen at room creation time.
type SpacePiratesRoom struct {
	tableID string
	config  models.SPConfigSnapshot

	mu             sync.Mutex
	tick           uint64
	world          *WorldState
	codec          *Codec
	clients        map[*spClient]bool
	seats          [MaxSeats]Seat
	seatReserved   [MaxSeats]bool
	seatPendingOps [MaxSeats]int

	units        map[string]*Unit
	projectiles  []*Projectile
	payoutBuffer []timedPayoutEvent

	nextUnitSeq         uint64
	nextProjSeq         uint64
	nextPayoutEventID   uint64
	harvSpawnCooldown   int
	patrolSpawnCooldown int

	bossMeterCurrentCents    int64
	bossActive               bool
	bossID                   string
	bossEscapeTicksRemaining uint32

	dbQueueMu    sync.Mutex
	dbQueue      []dbWriteOp
	dbNotify     chan struct{}
	dbOpExecutor func(dbWriteOp) // optional test hook; defaults to executeDBOp
	stopCh       chan struct{}
	stopOnce     sync.Once
	stopped      bool
}

// NewSpacePiratesRoom constructs a SpacePiratesRoom with an immutable snapshot of PostgreSQL's live SPCache & EnvCache.
func NewSpacePiratesRoom(tableID string) *SpacePiratesRoom {
	if tableID == "" {
		tableID = defaultTableID
	}

	cfg := normalizeSnapshot(db.SnapshotSPConfig())
	rs := cfg.Ruleset

	r := &SpacePiratesRoom{
		tableID:             tableID,
		config:              cfg,
		world:               NewWorldState(rs.ArenaWidth, rs.ArenaHeight, rs.TargetClusterCount, cfg.Resources),
		codec:               NewCodec(),
		clients:             make(map[*spClient]bool),
		units:               make(map[string]*Unit, 64),
		projectiles:         make([]*Projectile, 0, 128),
		payoutBuffer:        make([]timedPayoutEvent, 0, 16),
		patrolSpawnCooldown: secondsToTicks(rs.PatrolSpawnIntervalSec, 600),
		dbQueue:             make([]dbWriteOp, 0, 64),
		dbNotify:            make(chan struct{}, 1),
		stopCh:              make(chan struct{}),
	}
	for i := 0; i < MaxSeats; i++ {
		r.seats[i].SeatIndex = int8(i)
	}
	return r
}

func normalizeSnapshot(cfg models.SPConfigSnapshot) models.SPConfigSnapshot {
	rs := &cfg.Ruleset
	if rs.ArenaWidth <= 0 {
		rs.ArenaWidth = 2800.0
	}
	if rs.ArenaHeight <= 0 {
		rs.ArenaHeight = 1400.0
	}
	if rs.BossExpendedThreshold <= 0 {
		rs.BossExpendedThreshold = 40
	}
	if rs.BossWagerThresholdCents <= 0 {
		rs.BossWagerThresholdCents = 5000
	}
	if rs.BossEscapeSeconds <= 0 {
		rs.BossEscapeSeconds = 50
	}
	if rs.MaxActiveHarvesters <= 0 {
		rs.MaxActiveHarvesters = 8
	}
	if rs.TargetClusterCount <= 0 {
		rs.TargetClusterCount = 5
	}
	if rs.HarvesterSpawnIntervalSec <= 0 {
		rs.HarvesterSpawnIntervalSec = 2.0
	}
	if rs.HarvesterSparseIntervalSec <= 0 {
		rs.HarvesterSparseIntervalSec = 0.75
	}
	if rs.HarvesterSparseThreshold < 0 {
		rs.HarvesterSparseThreshold = 3
	}
	if rs.PatrolSpawnIntervalSec <= 0 {
		rs.PatrolSpawnIntervalSec = 15.0
	}
	if rs.MaxActiveHouseEscorts < 0 {
		rs.MaxActiveHouseEscorts = 16
	}
	if rs.TargetRTPBps < 5000 || rs.TargetRTPBps > 9900 {
		rs.TargetRTPBps = 9200
	}
	if len(rs.AllowedMultipliers) == 0 {
		rs.AllowedMultipliers = []int{1, 2, 5, 10, 25}
	}
	if cfg.Units == nil {
		cfg.Units = make(map[string]models.SPUnitConfig)
	}
	if cfg.Resources == nil {
		cfg.Resources = make(map[string]models.SPResource)
	}
	return cfg
}

func secondsToTicks(sec float64, fallback int) int {
	if sec <= 0 {
		return fallback
	}
	t := int(math.Round(sec * TickRateHz))
	if t < 1 {
		return 1
	}
	return t
}

func (r *SpacePiratesRoom) unitConfig(factionRole, unitClass string) (models.SPUnitConfig, bool) {
	cfg, ok := r.config.Units[factionRole+":"+unitClass]
	return cfg, ok
}

// Run starts the dedicated async PostgreSQL writer goroutine and the 60Hz simulation ticker.
func (r *SpacePiratesRoom) Run() {
	go r.dbWriterLoop()

	ticker := time.NewTicker(time.Second / TickRateHz)
	defer ticker.Stop()

	for {
		select {
		case <-r.stopCh:
			return
		case <-ticker.C:
			r.stepTick()
		}
	}
}

// ============================================================================
// 1. ASYNC POSTGRESQL WRITER (OVERFLOW-SAFE FIFO, NEVER BLOCKS 60Hz LOOP)
// ============================================================================

func (r *SpacePiratesRoom) enqueueDBOp(op dbWriteOp) {
	if op.playerID > 0 {
		trackPlayerDBOp(op.playerID)
	}
	r.dbQueueMu.Lock()
	r.dbQueue = append(r.dbQueue, op)
	r.dbQueueMu.Unlock()

	if r.dbNotify != nil {
		select {
		case r.dbNotify <- struct{}{}:
		default:
		}
	}
}

func (r *SpacePiratesRoom) popAllDBOps() []dbWriteOp {
	r.dbQueueMu.Lock()
	if len(r.dbQueue) == 0 {
		r.dbQueueMu.Unlock()
		return nil
	}
	ops := r.dbQueue
	r.dbQueue = make([]dbWriteOp, 0, 16)
	r.dbQueueMu.Unlock()
	return ops
}

func (r *SpacePiratesRoom) drainDBQueue() {
	exec := r.executeDBOp
	if r.dbOpExecutor != nil {
		exec = r.dbOpExecutor
	}
	for {
		ops := r.popAllDBOps()
		if len(ops) == 0 {
			return
		}
		for _, op := range ops {
			exec(op)
		}
	}
}

func (r *SpacePiratesRoom) dbWriterLoop() {
	syncTicker := time.NewTicker(3 * time.Second)
	defer syncTicker.Stop()

	for {
		select {
		case <-r.dbNotify:
			r.drainDBQueue()
		case <-syncTicker.C:
			r.refreshIdleSeatBalances()
		case <-r.stopCh:
			// Drain 100% of queued wallet/session writes strictly in FIFO order before exiting
			r.drainDBQueue()
			return
		}
	}
}

func (r *SpacePiratesRoom) executeDBOp(op dbWriteOp) {
	if op.playerID > 0 {
		defer finishPlayerDBOp(op.playerID)
	}

	switch op.kind {
	case dbOpAdjustWallet:
		mode := spGameMode
		sessID := op.sessionID
		var sessPtr *int64
		if sessID > 0 {
			sessPtr = &sessID
		}
		note := op.note
		newBal, err := db.AdjustWalletAtomic(op.playerID, op.deltaCents, op.entryType, &mode, sessPtr, nil, &note)
		if err != nil {
			log.Printf("⚠️ SpacePirates[%s] AdjustWalletAtomic failed (player=%d type=%s delta=%d): %v",
				r.tableID, op.playerID, op.entryType, op.deltaCents, err)
		}

		if op.seatIndex >= 0 && int(op.seatIndex) < MaxSeats {
			r.mu.Lock()
			seat := &r.seats[op.seatIndex]
			if seat.Occupied && seat.SessionID == op.sessionID {
				if r.seatPendingOps[op.seatIndex] > 0 {
					r.seatPendingOps[op.seatIndex]--
				}
				if errors.Is(err, db.ErrInsufficientFunds) {
					// Roll back unpaid ship if still active and reconcile balance with PostgreSQL
					if op.spawnedUnitID != "" {
						delete(r.units, op.spawnedUnitID)
					}
					if r.seatPendingOps[op.seatIndex] == 0 {
						seat.BalanceCents = newBal
					}
				} else if err == nil && r.seatPendingOps[op.seatIndex] == 0 {
					seat.BalanceCents = newBal
				}
			}
			r.mu.Unlock()
		}

	case dbOpCloseSession:
		endingBal := op.endingBalanceCents
		if op.playerID > 0 {
			if w, wErr := db.GetWalletByPlayerID(op.playerID); wErr == nil && w != nil {
				endingBal = w.BalanceCents
			}
		}
		if err := db.CloseTableSession(
			op.sessionID,
			endingBal,
			op.totalWageredCents,
			op.totalWonCents,
			op.unitsDeployed,
			op.unitsForfeited,
		); err != nil {
			log.Printf("⚠️ SpacePirates[%s] CloseTableSession(%d) failed: %v", r.tableID, op.sessionID, err)
		}
	}
}

// refreshIdleSeatBalances syncs seated players' balances from PostgreSQL when no DB ops are in flight,
// so live house_admin currency mints/revokes appear at the table within ~3 seconds.
func (r *SpacePiratesRoom) refreshIdleSeatBalances() {
	type idleSeatRef struct {
		seatIndex int8
		playerID  int
		sessionID int64
	}

	r.mu.Lock()
	refs := make([]idleSeatRef, 0, MaxSeats)
	for i := 0; i < MaxSeats; i++ {
		if r.seats[i].Occupied && r.seatPendingOps[i] == 0 {
			refs = append(refs, idleSeatRef{
				seatIndex: int8(i),
				playerID:  r.seats[i].PlayerID,
				sessionID: r.seats[i].SessionID,
			})
		}
	}
	r.mu.Unlock()

	for _, ref := range refs {
		w, err := db.GetWalletByPlayerID(ref.playerID)
		if err != nil {
			continue
		}
		r.mu.Lock()
		seat := &r.seats[ref.seatIndex]
		if seat.Occupied && seat.SessionID == ref.sessionID && r.seatPendingOps[ref.seatIndex] == 0 {
			seat.BalanceCents = w.BalanceCents
		}
		r.mu.Unlock()
	}
}

// ============================================================================
// 2. WEBSOCKET LIFECYCLE & CLIENT ACTIONS (PURE FLATBUFFERS)
// ============================================================================

func (r *SpacePiratesRoom) HandleWS(w http.ResponseWriter, req *http.Request) {
	authPlayerID := 0
	if rawTok := auth.ExtractToken(req); rawTok != "" {
		if claims, vErr := auth.VerifyToken(rawTok); vErr == nil {
			authPlayerID = claims.PlayerID
		} else {
			log.Printf("⚠️ SpacePirates[%s] WS token rejected for %s: %v", r.tableID, req.RemoteAddr, vErr)
		}
	}

	conn, err := spUpgrader.Upgrade(w, req, nil)
	if err != nil {
		log.Printf("⚠️ SpacePirates[%s] WS upgrade failed: %v", r.tableID, err)
		return
	}

	client := &spClient{
		conn:         conn,
		authPlayerID: authPlayerID,
		send:         make(chan []byte, clientSendQueueSize),
	}

	r.mu.Lock()
	r.clients[client] = true
	r.mu.Unlock()

	go client.writePump()
	log.Printf("🔌 SpacePirates[%s] client connected: %s", r.tableID, conn.RemoteAddr())

	defer func() {
		roomsMu.Lock()
		r.mu.Lock()
		delete(r.clients, client)
		if seatIdx := r.findSeatByConnLocked(conn); seatIdx >= 0 {
			r.vacateSeatLocked(seatIdx, "disconnect")
		}
		anyOccupiedOrReserved := false
		for i := 0; i < MaxSeats; i++ {
			if r.seats[i].Occupied || r.seatReserved[i] {
				anyOccupiedOrReserved = true
				break
			}
		}
		shouldStop := len(r.clients) == 0 && !anyOccupiedOrReserved && !r.stopped
		if shouldStop {
			r.stopped = true
			if activeRooms[r.tableID] == r {
				delete(activeRooms, r.tableID)
			}
			close(r.stopCh)
		}
		r.mu.Unlock()
		roomsMu.Unlock()

		client.closeSend()
		log.Printf("❌ SpacePirates[%s] client disconnected: %s", r.tableID, conn.RemoteAddr())
		if shouldStop {
			log.Printf("🧹 SpacePirates[%s] room shut down (empty); next entry will hydrate fresh config", r.tableID)
		}
	}()

	for {
		msgType, payload, err := conn.ReadMessage()
		if err != nil {
			break
		}
		if msgType != websocket.BinaryMessage {
			continue
		}

		act, err := DecodeClientAction(payload)
		if err != nil {
			log.Printf("⚠️ SpacePirates[%s] malformed client action from %s: %v", r.tableID, conn.RemoteAddr(), err)
			continue
		}

		switch act.Action {
		case SpacePirates.ClientActionTypeJoinSeat:
			// Enforce authenticated session identity; never trust client-supplied act.PlayerID
			if client.authPlayerID <= 0 {
				log.Printf("⚠️ SpacePirates[%s] rejected unauthenticated JoinSeat from %s", r.tableID, conn.RemoteAddr())
				continue
			}
			r.handleJoinSeat(client, client.authPlayerID, act.SeatIndex)
		case SpacePirates.ClientActionTypeLeaveSeat:
			r.mu.Lock()
			if seatIdx := r.findSeatByConnLocked(conn); seatIdx >= 0 {
				r.vacateSeatLocked(seatIdx, "leave_seat")
			}
			r.mu.Unlock()
		case SpacePirates.ClientActionTypeSetMultiplier:
			r.mu.Lock()
			r.handleSetMultiplierLocked(conn, act.Multiplier)
			r.mu.Unlock()
		case SpacePirates.ClientActionTypeDeployUnit:
			r.mu.Lock()
			r.handleDeployUnitLocked(conn, act.UnitType)
			r.mu.Unlock()
		}
	}
}

func (r *SpacePiratesRoom) findSeatByConnLocked(conn *websocket.Conn) int8 {
	for i := 0; i < MaxSeats; i++ {
		if r.seats[i].Occupied && r.seats[i].Conn == conn {
			return int8(i)
		}
	}
	return -1
}

// handleJoinSeat enforces global single-seat ownership, waits for any in-flight prior DB writes,
// loads real wallet balance, and opens a table_sessions row outside r.mu.
func (r *SpacePiratesRoom) handleJoinSeat(client *spClient, playerID int, preferredSeat int8) {
	if playerID <= 0 {
		return
	}

	// Step 0: Atomically claim global player seat ownership (blocks same-table & cross-table double-seating)
	if !claimGlobalPlayerSeat(playerID, r.tableID) {
		log.Printf("⚠️ SpacePirates[%s] rejected duplicate JoinSeat for player=%d (already seated/reserving)", r.tableID, playerID)
		return
	}
	seatCommitted := false
	defer func() {
		if !seatCommitted {
			releaseGlobalPlayerSeat(playerID, r.tableID)
		}
	}()

	// Step 1: Reserve a corner seat under lock.
	r.mu.Lock()
	if !r.clients[client] {
		r.mu.Unlock()
		return
	}
	if r.findSeatByConnLocked(client.conn) >= 0 {
		r.mu.Unlock()
		return
	}
	for i := 0; i < MaxSeats; i++ {
		if r.seats[i].Occupied && r.seats[i].PlayerID == playerID {
			r.mu.Unlock()
			return
		}
	}

	chosen := int8(-1)
	if preferredSeat >= 0 && int(preferredSeat) < MaxSeats && !r.seats[preferredSeat].Occupied && !r.seatReserved[preferredSeat] {
		chosen = preferredSeat
	} else {
		for i := 0; i < MaxSeats; i++ {
			if !r.seats[i].Occupied && !r.seatReserved[i] {
				chosen = int8(i)
				break
			}
		}
	}
	if chosen < 0 {
		r.mu.Unlock()
		return
	}
	r.seatReserved[chosen] = true
	r.mu.Unlock()

	// Step 2: Flush any prior async DB ops for playerID and query PostgreSQL outside r.mu so 60Hz tick never blocks.
	waitForPlayerDBFlush(playerID, 3*time.Second)

	wallet, err := db.GetWalletByPlayerID(playerID)
	if err != nil {
		log.Printf("⚠️ SpacePirates[%s] JoinSeat failed wallet lookup (player=%d): %v", r.tableID, playerID, err)
		r.mu.Lock()
		r.seatReserved[chosen] = false
		r.mu.Unlock()
		return
	}

	sessionID, err := db.OpenTableSession(r.tableID, playerID, chosen, wallet.BalanceCents)
	if err != nil {
		log.Printf("⚠️ SpacePirates[%s] OpenTableSession failed (player=%d table=%s): %v", r.tableID, playerID, r.tableID, err)
		r.mu.Lock()
		r.seatReserved[chosen] = false
		r.mu.Unlock()
		return
	}

	rs := r.config.Ruleset
	defaultMult := uint8(1)
	if len(rs.AllowedMultipliers) > 0 && rs.AllowedMultipliers[0] > 0 && rs.AllowedMultipliers[0] <= 255 {
		defaultMult = uint8(rs.AllowedMultipliers[0])
	}

	// Step 3: Commit seat under lock (guard against disconnect while DB call was in flight).
	r.mu.Lock()
	r.seatReserved[chosen] = false
	if !r.clients[client] {
		r.mu.Unlock()
		r.enqueueDBOp(dbWriteOp{
			kind:               dbOpCloseSession,
			sessionID:          sessionID,
			playerID:           playerID,
			endingBalanceCents: wallet.BalanceCents,
		})
		return
	}

	r.seats[chosen] = Seat{
		SeatIndex:        chosen,
		Occupied:         true,
		Conn:             client.conn,
		PlayerID:         playerID,
		SessionID:        sessionID,
		Username:         wallet.Username,
		BalanceCents:     wallet.BalanceCents,
		ActiveMultiplier: defaultMult,
	}
	r.seatPendingOps[chosen] = 0
	seatCommitted = true
	r.mu.Unlock()

	log.Printf("🪑 SpacePirates[%s] %s (player=%d) joined seat %d (session=%d, bal=%dc)",
		r.tableID, wallet.Username, playerID, chosen, sessionID, wallet.BalanceCents)
}

// vacateSeatLocked enforces Forfeit-on-Exit, removes all seat entities, and queues session close.
func (r *SpacePiratesRoom) vacateSeatLocked(seatIdx int8, reason string) {
	if seatIdx < 0 || int(seatIdx) >= MaxSeats {
		return
	}
	seat := r.seats[seatIdx]
	if !seat.Occupied {
		return
	}

	// 1. Immediately delete all active player units for this seat (no refund, no Boss Meter credit)
	forfeited := 0
	for id, u := range r.units {
		if !u.IsHouse && u.SeatIndex == seatIdx {
			delete(r.units, id)
			forfeited++
		}
	}

	// 2. Immediately delete all in-flight projectiles for this seat
	keptProj := r.projectiles[:0]
	for _, p := range r.projectiles {
		if !p.IsHouse && p.SeatIndex == seatIdx {
			continue
		}
		keptProj = append(keptProj, p)
	}
	r.projectiles = keptProj

	// 3. Delete active Cryo clouds for this seat so no ghost kill payout fires after session close
	if r.world != nil {
		keptClouds := r.world.CryoClouds[:0]
		for _, cl := range r.world.CryoClouds {
			if cl.SeatIndex == seatIdx {
				continue
			}
			keptClouds = append(keptClouds, cl)
		}
		r.world.CryoClouds = keptClouds
	}

	seat.UnitsForfeited += forfeited

	// 4. Queue SESSION_FORFEIT audit row if active ships were forfeited
	if forfeited > 0 {
		r.enqueueDBOp(dbWriteOp{
			kind:       dbOpAdjustWallet,
			seatIndex:  -1, // seat is vacating; do not touch live seat state on completion
			sessionID:  seat.SessionID,
			playerID:   seat.PlayerID,
			deltaCents: 0,
			entryType:  "SESSION_FORFEIT",
			note:       fmt.Sprintf("Forfeited %d active units on %s", forfeited, reason),
		})
	}

	// 5. Queue CloseTableSession (runs strictly after prior wallet ops in single dbWriter goroutine)
	r.enqueueDBOp(dbWriteOp{
		kind:               dbOpCloseSession,
		sessionID:          seat.SessionID,
		playerID:           seat.PlayerID,
		endingBalanceCents: seat.BalanceCents,
		totalWageredCents:  seat.TotalWagered,
		totalWonCents:      seat.TotalWon,
		unitsDeployed:      seat.UnitsDeployed,
		unitsForfeited:     seat.UnitsForfeited,
	})

	// 6. Clear seat slot & release global single-seat lock
	r.seats[seatIdx] = Seat{SeatIndex: seatIdx}
	r.seatPendingOps[seatIdx] = 0
	releaseGlobalPlayerSeat(seat.PlayerID, r.tableID)

	log.Printf("🚪 SpacePirates[%s] %s vacated seat %d (%s, forfeited=%d, endBal=%dc)",
		r.tableID, seat.Username, seatIdx, reason, forfeited, seat.BalanceCents)
}

func (r *SpacePiratesRoom) handleSetMultiplierLocked(conn *websocket.Conn, mult uint8) {
	seatIdx := r.findSeatByConnLocked(conn)
	if seatIdx < 0 {
		return
	}

	rs := r.config.Ruleset
	allowed := false
	for _, m := range rs.AllowedMultipliers {
		if m == int(mult) {
			allowed = true
			break
		}
	}
	if !allowed {
		return
	}
	r.seats[seatIdx].ActiveMultiplier = mult
}

func (r *SpacePiratesRoom) handleDeployUnitLocked(conn *websocket.Conn, unitType string) {
	seatIdx := r.findSeatByConnLocked(conn)
	if seatIdx < 0 {
		return
	}

	cfg, ok := r.unitConfig("player", unitType)
	if !ok || !cfg.IsEnabled {
		return
	}

	seat := &r.seats[seatIdx]
	mult := seat.ActiveMultiplier
	if mult == 0 {
		mult = 1
	}

	costCents := cfg.BaseCostCents * int64(mult)
	if costCents <= 0 || seat.BalanceCents < costCents {
		return
	}

	// Immediately update in-memory wallet & session stats and dispatch async DB ledger write
	seat.BalanceCents -= costCents
	seat.TotalWagered += costCents
	seat.UnitsDeployed++
	r.seatPendingOps[seatIdx]++

	// Wager-weighted Boss Meter fills immediately on paid deploy while no Boss is active
	if !r.bossActive {
		r.bossMeterCurrentCents += costCents
	}

	// Spawn ship at the player's corner base facing arena center
	spawns := SeatSpawnPoints(r.world.ArenaWidth, r.world.ArenaHeight)
	base := spawns[seatIdx]
	spawnPos := Vec2{
		X: base.X + (rand.Float64()*2-1)*22.0,
		Y: base.Y + (rand.Float64()*2-1)*22.0,
	}
	centerAngle := math.Atan2(r.world.ArenaHeight/2-spawnPos.Y, r.world.ArenaWidth/2-spawnPos.X)

	r.nextUnitSeq++
	id := fmt.Sprintf("p%d-%d", seatIdx, r.nextUnitSeq)

	r.enqueueDBOp(dbWriteOp{
		kind:          dbOpAdjustWallet,
		seatIndex:     seatIdx,
		sessionID:     seat.SessionID,
		playerID:      seat.PlayerID,
		deltaCents:    -costCents,
		entryType:     "UNIT_DEPLOY",
		note:          fmt.Sprintf("Deploy %s @ %dx", unitType, mult),
		spawnedUnitID: id,
	})

	u := &Unit{
		ID:              id,
		UnitType:        cfg.UnitClass,
		FactionRole:     cfg.FactionRole,
		OwnerID:         fmt.Sprintf("seat-%d", seatIdx),
		SeatIndex:       seatIdx,
		IsHouse:         false,
		WeightClass:     cfg.WeightClass,
		Pos:             spawnPos,
		Angle:           centerAngle,
		Shields:         NewUniformVitals(cfg.ShieldBase),
		Hull:            NewUniformVitals(cfg.HullBase),
		ShieldBase:      cfg.ShieldBase,
		HullBase:        cfg.HullBase,
		Speed:           cfg.Speed,
		TurnRate:        cfg.TurnRate,
		AIState:         "DEPLOY",
		AIBehavior:      cfg.AIBehavior,
		MaxCooldown:     cfg.MaxCooldown,
		CurrentAmmo:     cfg.MaxAmmo,
		MaxAmmo:         cfg.MaxAmmo,
		DamagePerShot:   cfg.DamagePerShot,
		ProjectileSpeed: cfg.ProjectileSpeed,
		ProjectileRange: cfg.ProjectileRange,
		OptimalRange:    cfg.OptimalRange,
		ProjType:        cfg.ProjType,
		CanFire:         cfg.CanFire,
		BetMultiplier:   mult,
		WagerCents:      costCents,
		CryoRadius:      cfg.CryoRadius,
		CryoDuration:    int(math.Round(cfg.CryoDurationSeconds * TickRateHz)),
		CryoSlow:        cfg.CryoSlowFactor,
	}
	r.units[id] = u
}

// ============================================================================
// 3. 60Hz SIMULATION LOOP
// ============================================================================

func (r *SpacePiratesRoom) stepTick() {
	r.mu.Lock()
	r.tick++

	rs := r.config.Ruleset

	// 1. Advance drifting asteroid clusters, edge wraps & Cryo cloud timers
	detachedClusters := r.world.Step()

	// 2. Maintain House harvesters + escorts, patrol waves, and Boss Meter trigger / countdown
	r.stepHouseSpawnersLocked(rs)

	// 3. Autonomous AI (House Harvesters, Escorts, Boss, Per-Seat Player Dynamic Squads)
	StepAI(r.units, r.world, detachedClusters, r.bossEscapeTicksRemaining, r.config.Resources, r.tick)

	// 4. Universal 60Hz Environmental Physics (Gravity, Repulsion, Gas Giant layers, Nebula stealth/drag, Belts, Comets)
	for _, u := range r.units {
		if u.IsDestroyed {
			continue
		}
		StepUnitEnvPhysics(u, r.world)
	}

	// 5. Asymmetric WeightClass Ship-to-Ship Shoving Collisions (zero collision damage)
	r.resolveShipShovingLocked()

	// 5. Weapons firing & player finite-ammo self-destruct
	r.stepWeaponsLocked()

	// 6. Projectiles, asteroid cover blocking & directional combat damage
	r.stepProjectilesLocked()

	// 7. Cryo cloud AoE probabilistic ticks & last-hit attribution
	r.stepCryoCloudsLocked()

	// 7b. Regenerate cosmetic House shields so reactive hit-spark VFX fire crisply on every impact
	r.regenCosmeticHouseShieldsLocked()

	// 8. Prune destroyed/escaped units & update Boss status
	r.cleanupDestroyedLocked()

	// 9. Advance payout event TTLs and collect active events for snapshot
	activePayouts := r.collectPayoutEventsLocked()

	// Skip FlatBuffers encoding & broadcast when no clients are connected
	if len(r.clients) == 0 {
		r.mu.Unlock()
		return
	}

	// 10. Serialize pure binary FlatBuffers snapshot, release lock, then fan out non-blockingly
	bossThresh := rs.BossWagerThresholdCents
	if bossThresh <= 0 {
		bossThresh = 5000
	}
	bossCur := r.bossMeterCurrentCents
	if bossCur < 0 {
		bossCur = 0
	} else if bossCur > bossThresh {
		bossCur = bossThresh
	}
	snap := ServerStateSnapshot{
		Tick:                     r.tick,
		TableID:                  r.tableID,
		World:                    r.world,
		Units:                    r.units,
		Projectiles:              r.projectiles,
		Seats:                    r.seats,
		PayoutEvents:             activePayouts,
		BossMeterCurrent:         uint32(bossCur),
		BossMeterThreshold:       uint32(bossThresh),
		BossActive:               r.bossActive,
		BossEscapeTicksRemaining: r.bossEscapeTicksRemaining,
	}
	frame := r.codec.EncodeServerState(snap)

	clients := make([]*spClient, 0, len(r.clients))
	for c := range r.clients {
		clients = append(clients, c)
	}
	r.mu.Unlock()

	for _, c := range clients {
		c.enqueue(frame)
	}
}

// --- HOUSE SPAWNERS & BOSS METER (100% DATA-DRIVEN FROM FROZEN ROOM CONFIG) ---

func (r *SpacePiratesRoom) countActiveHouseEscortsLocked() int {
	count := 0
	for _, u := range r.units {
		if !u.IsDestroyed && u.IsHouse && !u.IsHarvester && !u.IsBoss {
			count++
		}
	}
	return count
}

func (r *SpacePiratesRoom) countActiveLeadsForSquadLocked(squadID int) int {
	count := 0
	for _, u := range r.units {
		if !u.IsDestroyed && u.IsHouse && u.SquadConfigID == squadID {
			count++
		}
	}
	return count
}

func (r *SpacePiratesRoom) stepHouseSpawnersLocked(rs models.SPRuleset) {
	// 1. Boss Meter trigger (wager-weighted integer cents) & active escape countdown
	if r.bossActive {
		if r.bossEscapeTicksRemaining > 0 {
			r.bossEscapeTicksRemaining--
		}
	} else if rs.BossWagerThresholdCents > 0 && r.bossMeterCurrentCents >= rs.BossWagerThresholdCents {
		r.spawnJackpotBossLocked(rs)
	}

	// 2. Standalone Patrol Wave director (optional patrol_wave entries in sp_house_squads)
	r.stepPatrolWaveSpawnerLocked(rs)

	// 3. Harvester Convoy director
	activeHarvesters := 0
	for _, u := range r.units {
		if !u.IsDestroyed && u.IsHouse && u.IsHarvester {
			activeHarvesters++
		}
	}

	if r.harvSpawnCooldown > 0 {
		r.harvSpawnCooldown--
		return
	}
	if activeHarvesters >= rs.MaxActiveHarvesters {
		return
	}

	availableHarvClasses := r.collectAvailableHarvesterClassesLocked()
	if len(availableHarvClasses) == 0 {
		r.harvSpawnCooldown = TickRateHz
		return
	}

	spawned := r.spawnHarvesterConvoyLocked(rs, availableHarvClasses)
	if !spawned {
		r.harvSpawnCooldown = TickRateHz
		return
	}

	if activeHarvesters+1 < rs.HarvesterSparseThreshold {
		r.harvSpawnCooldown = secondsToTicks(rs.HarvesterSparseIntervalSec, 45)
	} else {
		r.harvSpawnCooldown = secondsToTicks(rs.HarvesterSpawnIntervalSec, 120)
	}
}

func (r *SpacePiratesRoom) collectAvailableHarvesterClassesLocked() map[string]int {
	counts := make(map[string]int)
	for _, obj := range r.world.Env.Objects {
		for _, c := range obj.Components {
			if !c.IsNode || c.ResourceKey == "" {
				continue
			}
			if c.Pos.X < 60 || c.Pos.X > r.world.ArenaWidth-60 || c.Pos.Y < 60 || c.Pos.Y > r.world.ArenaHeight-60 {
				continue
			}
			if res, ok := r.config.Resources[c.ResourceKey]; ok && res.HarvesterUnitClass != "" {
				counts[res.HarvesterUnitClass]++
			}
		}
	}
	return counts
}

func (r *SpacePiratesRoom) spawnHarvesterConvoyLocked(rs models.SPRuleset, availableHarvClasses map[string]int) bool {
	// Prefer data-driven harvester_convoy entries from sp_house_squads
	eligible := make([]models.SPHouseSquad, 0, len(r.config.Squads))
	totalWeight := 0
	hasAnyHarvesterSquads := false

	for _, sq := range r.config.Squads {
		if sq.TriggerType != "harvester_convoy" {
			continue
		}
		hasAnyHarvesterSquads = true
		nodeCount := availableHarvClasses[sq.LeadUnitClass]
		if nodeCount <= 0 {
			continue
		}
		role := sq.LeadFactionRole
		if role == "" {
			role = "house_harvester"
		}
		cfg, ok := r.unitConfig(role, sq.LeadUnitClass)
		if !ok || !cfg.IsEnabled {
			continue
		}
		if sq.MaxConcurrent > 0 && r.countActiveLeadsForSquadLocked(sq.SquadID) >= sq.MaxConcurrent {
			continue
		}
		w := sq.SpawnWeight
		if w < 1 {
			w = 1
		}
		// Weight slightly by matching node presence while honoring admin squad weight
		effWeight := w * nodeCount
		eligible = append(eligible, sq)
		totalWeight += effWeight
	}

	if len(eligible) > 0 && totalWeight > 0 {
		roll := rand.Intn(totalWeight)
		chosen := eligible[0]
		for _, sq := range eligible {
			w := sq.SpawnWeight
			if w < 1 {
				w = 1
			}
			roll -= w * availableHarvClasses[sq.LeadUnitClass]
			if roll < 0 {
				chosen = sq
				break
			}
		}

		role := chosen.LeadFactionRole
		if role == "" {
			role = "house_harvester"
		}
		cfg, ok := r.unitConfig(role, chosen.LeadUnitClass)
		if !ok || !cfg.IsEnabled {
			return false
		}

		pos, heading := r.world.RandomEdgeSpawn()
		harvID := r.spawnHouseUnitLocked(cfg, pos, heading, true, false, "", chosen.SquadID, 0)
		r.spawnEscortCompositionLocked(rs, chosen.Escorts, harvID, pos, heading)
		return true
	}

	// Graceful pre-migration-006 fallback only when zero harvester_convoy squads exist at all
	if hasAnyHarvesterSquads {
		return false
	}

	classes := make([]string, 0, len(availableHarvClasses))
	for cls := range availableHarvClasses {
		if cfg, ok := r.unitConfig("house_harvester", cls); ok && cfg.IsEnabled {
			classes = append(classes, cls)
		}
	}
	if len(classes) == 0 {
		return false
	}
	chosenClass := classes[rand.Intn(len(classes))]
	cfg, _ := r.unitConfig("house_harvester", chosenClass)
	pos, heading := r.world.RandomEdgeSpawn()
	harvID := r.spawnHouseUnitLocked(cfg, pos, heading, true, false, "", 0, 0)
	escortCount := 1
	if chosenClass == "grav_extractor" {
		escortCount = 2
	}
	r.spawnEscortCompositionLocked(rs, []models.SPHouseSquadEscort{{UnitClass: "viper_interceptor", Count: escortCount}}, harvID, pos, heading)
	return true
}

func (r *SpacePiratesRoom) stepPatrolWaveSpawnerLocked(rs models.SPRuleset) {
	if r.patrolSpawnCooldown > 0 {
		r.patrolSpawnCooldown--
		return
	}

	eligible := make([]models.SPHouseSquad, 0, len(r.config.Squads))
	totalWeight := 0
	for _, sq := range r.config.Squads {
		if sq.TriggerType != "patrol_wave" {
			continue
		}
		role := sq.LeadFactionRole
		if role == "" {
			role = "house_escort"
		}
		cfg, ok := r.unitConfig(role, sq.LeadUnitClass)
		if !ok || !cfg.IsEnabled {
			continue
		}
		if sq.MaxConcurrent > 0 && r.countActiveLeadsForSquadLocked(sq.SquadID) >= sq.MaxConcurrent {
			continue
		}
		w := sq.SpawnWeight
		if w < 1 {
			w = 1
		}
		eligible = append(eligible, sq)
		totalWeight += w
	}

	if len(eligible) == 0 || totalWeight <= 0 {
		r.patrolSpawnCooldown = secondsToTicks(rs.PatrolSpawnIntervalSec, 900)
		return
	}

	if rs.MaxActiveHouseEscorts > 0 && r.countActiveHouseEscortsLocked() >= rs.MaxActiveHouseEscorts {
		r.patrolSpawnCooldown = 2 * TickRateHz
		return
	}

	roll := rand.Intn(totalWeight)
	chosen := eligible[0]
	for _, sq := range eligible {
		w := sq.SpawnWeight
		if w < 1 {
			w = 1
		}
		roll -= w
		if roll < 0 {
			chosen = sq
			break
		}
	}

	role := chosen.LeadFactionRole
	if role == "" {
		role = "house_escort"
	}
	leadCfg, ok := r.unitConfig(role, chosen.LeadUnitClass)
	if !ok || !leadCfg.IsEnabled {
		r.patrolSpawnCooldown = secondsToTicks(rs.PatrolSpawnIntervalSec, 900)
		return
	}

	pos, heading := r.world.RandomEdgeSpawn()
	leadID := r.spawnHouseUnitLocked(leadCfg, pos, heading, false, false, "", chosen.SquadID, 0)
	r.spawnEscortCompositionLocked(rs, chosen.Escorts, leadID, pos, heading)

	intervalSec := chosen.SpawnIntervalSec
	if intervalSec <= 0 {
		intervalSec = rs.PatrolSpawnIntervalSec
	}
	r.patrolSpawnCooldown = secondsToTicks(intervalSec, 900)
}

func (r *SpacePiratesRoom) spawnJackpotBossLocked(rs models.SPRuleset) {
	eligible := make([]models.SPHouseSquad, 0, len(r.config.Squads))
	totalWeight := 0
	for _, sq := range r.config.Squads {
		if sq.TriggerType != "boss_event" {
			continue
		}
		role := sq.LeadFactionRole
		if role == "" {
			role = "house_boss"
		}
		cfg, ok := r.unitConfig(role, sq.LeadUnitClass)
		if !ok || !cfg.IsEnabled {
			continue
		}
		w := sq.SpawnWeight
		if w < 1 {
			w = 1
		}
		eligible = append(eligible, sq)
		totalWeight += w
	}

	var bossCfg models.SPUnitConfig
	var escorts []models.SPHouseSquadEscort
	var squadConfigID int
	found := false

	if len(eligible) > 0 && totalWeight > 0 {
		roll := rand.Intn(totalWeight)
		chosen := eligible[0]
		for _, sq := range eligible {
			w := sq.SpawnWeight
			if w < 1 {
				w = 1
			}
			roll -= w
			if roll < 0 {
				chosen = sq
				break
			}
		}
		role := chosen.LeadFactionRole
		if role == "" {
			role = "house_boss"
		}
		if cfg, ok := r.unitConfig(role, chosen.LeadUnitClass); ok && cfg.IsEnabled {
			bossCfg = cfg
			escorts = chosen.Escorts
			squadConfigID = chosen.SquadID
			found = true
		}
	}

	// Fallback if no boss_event squad is configured yet
	if !found {
		if cfg, ok := r.unitConfig("house_boss", "flagship"); ok && cfg.IsEnabled {
			bossCfg = cfg
			escorts = []models.SPHouseSquadEscort{{UnitClass: "command_escort", Count: 2}}
			found = true
		} else {
			for _, u := range r.config.Units {
				if u.FactionRole == "house_boss" && u.IsEnabled {
					bossCfg = u
					found = true
					break
				}
			}
		}
	}
	if !found {
		return
	}

	pos, heading := r.world.RandomEdgeSpawn()
	bossID := r.spawnHouseUnitLocked(bossCfg, pos, heading, false, true, "", squadConfigID, rand.Float64()*2*math.Pi)

	r.bossActive = true
	r.bossID = bossID
	r.bossMeterCurrentCents = 0
	r.bossEscapeTicksRemaining = uint32(rs.BossEscapeSeconds * TickRateHz)

	r.spawnEscortCompositionLocked(rs, escorts, bossID, pos, heading)
	log.Printf("👑 SpacePirates[%s] JACKPOT BOSS spawned (%s / %s, escape=%ds)", r.tableID, bossID, bossCfg.UnitClass, rs.BossEscapeSeconds)
}

func (r *SpacePiratesRoom) spawnEscortCompositionLocked(
	rs models.SPRuleset,
	escorts []models.SPHouseSquadEscort,
	vipID string,
	origin Vec2,
	heading float64,
) {
	if len(escorts) == 0 {
		return
	}
	activeEscorts := r.countActiveHouseEscortsLocked()
	slotIndex := 0

	for _, entry := range escorts {
		if entry.Count <= 0 || entry.UnitClass == "" {
			continue
		}
		cfg, ok := r.unitConfig("house_escort", entry.UnitClass)
		if !ok || !cfg.IsEnabled {
			continue
		}
		for i := 0; i < entry.Count; i++ {
			if rs.MaxActiveHouseEscorts > 0 && activeEscorts >= rs.MaxActiveHouseEscorts {
				return
			}
			offsetAngle := heading + math.Pi*0.5*float64((slotIndex%2)*2-1) + float64(slotIndex/2)*0.35
			spawnPos := Vec2{
				X: clampFloat(origin.X+math.Cos(offsetAngle)*55.0, 25, r.world.ArenaWidth-25),
				Y: clampFloat(origin.Y+math.Sin(offsetAngle)*55.0, 25, r.world.ArenaHeight-25),
			}
			r.spawnHouseUnitLocked(cfg, spawnPos, heading, false, false, vipID, 0, float64(slotIndex)*math.Pi)
			activeEscorts++
			slotIndex++
		}
	}
}

func (r *SpacePiratesRoom) spawnHouseUnitLocked(
	cfg models.SPUnitConfig,
	pos Vec2,
	heading float64,
	isHarvester bool,
	isBoss bool,
	buddyID string,
	squadConfigID int,
	sweepPhase float64,
) string {
	r.nextUnitSeq++
	prefix := "h-esc"
	aiState := "ESCORT"
	if isHarvester {
		prefix = "h-harv"
		aiState = "APPROACH"
	} else if isBoss {
		prefix = "h-boss"
		aiState = "BOSS_PATROL"
	} else if buddyID == "" {
		aiState = "SEEK"
	}

	id := fmt.Sprintf("%s-%d", prefix, r.nextUnitSeq)
	r.units[id] = &Unit{
		ID:                id,
		UnitType:          cfg.UnitClass,
		FactionRole:       cfg.FactionRole,
		OwnerID:           "house",
		SeatIndex:         -1,
		IsHouse:           true,
		IsHarvester:       isHarvester,
		IsBoss:            isBoss,
		WeightClass:       cfg.WeightClass,
		Pos:               pos,
		Angle:             heading,
		Shields:           NewUniformVitals(cfg.ShieldBase),
		Hull:              NewUniformVitals(cfg.HullBase),
		ShieldBase:        cfg.ShieldBase,
		HullBase:          cfg.HullBase,
		Speed:             cfg.Speed,
		TurnRate:          cfg.TurnRate,
		AIState:           aiState,
		AIBehavior:        cfg.AIBehavior,
		BuddyID:           buddyID,
		SquadConfigID:     squadConfigID,
		MaxCooldown:       cfg.MaxCooldown,
		MaxAmmo:           -1,
		CurrentAmmo:       -1,
		DamagePerShot:     cfg.DamagePerShot,
		ProjectileSpeed:   cfg.ProjectileSpeed,
		ProjectileRange:   cfg.ProjectileRange,
		OptimalRange:      cfg.OptimalRange,
		ProjType:          cfg.ProjType,
		CanFire:           cfg.CanFire,
		FillDurationTicks: cfg.FillDurationSeconds * TickRateHz,
		BaseBountyCents:   cfg.BaseBountyCents,
		SweepPhase:        sweepPhase,
	}
	return id
}

// --- ASYMMETRIC WEIGHTCLASS SHOVING COLLISIONS ---

func shipCollisionRadius(unitType string, weightClass int) float64 {
	return envphysics.ShipHitboxRadius(unitType, weightClass)
}

func (r *SpacePiratesRoom) resolveShipShovingLocked() {
	alive := make([]*Unit, 0, len(r.units))
	for _, u := range r.units {
		if !u.IsDestroyed {
			alive = append(alive, u)
		}
	}

	n := len(alive)
	for i := 0; i < n; i++ {
		a := alive[i]
		rA := shipCollisionRadius(a.UnitType, a.WeightClass)
		wA := float64(a.WeightClass)
		if wA < 1 {
			wA = 1
		}

		for j := i + 1; j < n; j++ {
			b := alive[j]
			dx := a.Pos.X - b.Pos.X
			dy := a.Pos.Y - b.Pos.Y
			minDist := rA + shipCollisionRadius(b.UnitType, b.WeightClass)
			distSq := dx*dx + dy*dy
			if distSq >= minDist*minDist {
				continue
			}

			var nx, ny, dist float64
			if distSq < 0.0001 {
				ang := float64((i+j)%8) * (math.Pi / 4.0)
				nx, ny = math.Cos(ang), math.Sin(ang)
				dist = 0.01
			} else {
				dist = math.Sqrt(distSq)
				nx, ny = dx/dist, dy/dist
			}

			overlap := minDist - dist
			wB := float64(b.WeightClass)
			if wB < 1 {
				wB = 1
			}
			totalW := wA + wB

			// Heavier units shove lighter units proportionally more; zero collision damage.
			ratioA := wB / totalW
			ratioB := wA / totalW
			pushA := overlap * ratioA
			pushB := overlap * ratioB

			a.Pos.X += nx * pushA
			a.Pos.Y += ny * pushA
			b.Pos.X -= nx * pushB
			b.Pos.Y -= ny * pushB

			// Cancel inward relative normal velocity on hitbox touch so ships do not bounce or grind.
			relVx := a.Vel.X - b.Vel.X
			relVy := a.Vel.Y - b.Vel.Y
			relNormal := relVx*nx + relVy*ny
			if relNormal < 0 {
				a.Vel.X -= nx * relNormal * ratioA
				a.Vel.Y -= ny * relNormal * ratioA
				b.Vel.X += nx * relNormal * ratioB
				b.Vel.Y += ny * relNormal * ratioB
			}

			if a.AIState != "ESCAPE" {
				a.Pos.X = clampFloat(a.Pos.X, 25, r.world.ArenaWidth-25)
				a.Pos.Y = clampFloat(a.Pos.Y, 25, r.world.ArenaHeight-25)
			}
			if b.AIState != "ESCAPE" {
				b.Pos.X = clampFloat(b.Pos.X, 25, r.world.ArenaWidth-25)
				b.Pos.Y = clampFloat(b.Pos.Y, 25, r.world.ArenaHeight-25)
			}
		}
	}
}

// --- WEAPONS, FINITE AMMO SELF-DESTRUCT, PROJECTILES & CRYO CLOUDS ---

func (r *SpacePiratesRoom) stepWeaponsLocked() {
	for _, u := range r.units {
		if u.IsDestroyed {
			continue
		}
		if u.Cooldown > 0 {
			u.Cooldown--
		}
		if !u.IsFiring || !u.CanFire || u.Cooldown > 0 || u.ProjectileSpeed <= 0 {
			continue
		}

		// Spawn projectile stamped with unit's locked BetMultiplier, SeatIndex & per-shot wager value
		r.nextProjSeq++
		life := int(math.Ceil(u.ProjectileRange / u.ProjectileSpeed))
		if life < 2 {
			life = 2
		}
		shotValueCents := 0.0
		if !u.IsHouse && u.MaxAmmo > 0 && u.WagerCents > 0 {
			shotValueCents = float64(u.WagerCents) / float64(u.MaxAmmo)
		}
		muzzle := shipCollisionRadius(u.UnitType, u.WeightClass) + 6.0
		p := &Projectile{
			ID:             fmt.Sprintf("pr-%d", r.nextProjSeq),
			OwnerID:        u.OwnerID,
			ShooterUnitID:  u.ID,
			SeatIndex:      u.SeatIndex,
			IsHouse:        u.IsHouse,
			ProjType:       u.ProjType,
			Pos:            Vec2{X: u.Pos.X + math.Cos(u.Angle)*muzzle, Y: u.Pos.Y + math.Sin(u.Angle)*muzzle},
			PrevPos:        u.Pos,
			JustSpawned:    true,
			Vel:            Vec2{X: math.Cos(u.Angle) * u.ProjectileSpeed, Y: math.Sin(u.Angle) * u.ProjectileSpeed},
			Life:           life,
			Damage:         u.DamagePerShot,
			ShotValueCents: shotValueCents,
			BetMultiplier:  u.BetMultiplier,
			CryoRadius:     u.CryoRadius,
			CryoDuration:   u.CryoDuration,
			CryoSlow:       u.CryoSlow,
		}
		r.projectiles = append(r.projectiles, p)
		u.Cooldown = u.MaxCooldown

		// Finite Ammo Self-Destruct for deployed player ships
		if !u.IsHouse && u.MaxAmmo > 0 {
			u.CurrentAmmo--
			if u.CurrentAmmo <= 0 {
				u.IsDestroyed = true
			}
		}
	}
}

func (r *SpacePiratesRoom) stepProjectilesLocked() {
	kept := r.projectiles[:0]

	for _, p := range r.projectiles {
		sweepStart := p.Pos
		if p.JustSpawned {
			sweepStart = p.PrevPos
			p.JustSpawned = false
		}
		p.PrevPos = p.Pos
		p.Pos.X += p.Vel.X
		p.Pos.Y += p.Vel.Y
		p.Life--

		// Swept Tactical Cover & Singularity Rift Projectile Refraction
		coverBlocked, coverT, coverPos := ApplyProjectileEnvPhysicsSwept(sweepStart, p, r.world)

		// Swept Ship Hit Detection: resolve whichever (ship or cover) occurred earliest along sweepStart -> p.Pos
		var bestUnit *Unit
		bestT := 2.0
		if coverBlocked {
			bestT = coverT
		}
		segA := envphysics.Vec2{X: sweepStart.X, Y: sweepStart.Y}
		segB := envphysics.Vec2{X: p.Pos.X, Y: p.Pos.Y}
		for _, u := range r.units {
			if u.IsDestroyed || u.IsHouse == p.IsHouse {
				continue // Everyone vs. The House: players never hit players, House never hits House
			}
			hitR := shipCollisionRadius(u.UnitType, u.WeightClass)
			hitT, hit := envphysics.SegmentCircleHitT(segA, segB, envphysics.Vec2{X: u.Pos.X, Y: u.Pos.Y}, hitR)
			if hit && hitT < bestT {
				bestT = hitT
				bestUnit = u
			}
		}

		if bestUnit != nil {
			hitPos := Vec2{
				X: sweepStart.X + (p.Pos.X-sweepStart.X)*bestT,
				Y: sweepStart.Y + (p.Pos.Y-sweepStart.Y)*bestT,
			}
			if p.ProjType == "cryo" {
				r.detonateCryoShellLocked(p, hitPos)
			} else if !p.IsHouse {
				// Authoritative probabilistic fish-table RTP kill roll (memoryless, snipe-proof)
				r.rollProbabilisticHouseKillLocked(bestUnit, hitPos, p.ShotValueCents, p.SeatIndex, p.BetMultiplier)
			} else {
				// Record House attacker on Player ships so any hit triggers universal self-defense retaliation
				if p.IsHouse && !bestUnit.IsHouse && p.ShooterUnitID != "" {
					bestUnit.LastAttackerID = p.ShooterUnitID
					bestUnit.LastAttackedTick = r.tick
				}
				if applyDirectionalDamage(bestUnit, hitPos, p.Damage) {
					// House fire against player ships uses standard directional Shield + Hull attrition
					r.handleUnitKilledLocked(bestUnit, p.SeatIndex, p.BetMultiplier)
				}
			}
			continue
		}

		if coverBlocked {
			// AoE payloads (including Cryo shells) detonate on cover impact at the impact point
			if p.ProjType == "cryo" {
				r.detonateCryoShellLocked(p, coverPos)
			}
			continue
		}

		// Remove projectiles that exit the arena frame (after checking swept hits inside the frame)
		if p.Pos.X < -60 || p.Pos.X > r.world.ArenaWidth+60 || p.Pos.Y < -60 || p.Pos.Y > r.world.ArenaHeight+60 {
			continue
		}

		if p.Life <= 0 {
			// Cryo flak airbursts into an AoE cloud at max range
			if p.ProjType == "cryo" {
				r.detonateCryoShellLocked(p, p.Pos)
			}
			continue
		}

		kept = append(kept, p)
	}

	r.projectiles = kept
}

// cryptoRandFloat64 returns a cryptographically secure uniform float64 in [0, 1).
func cryptoRandFloat64() float64 {
	var b [8]byte
	if _, err := crand.Read(b[:]); err != nil {
		return rand.Float64()
	}
	v := binary.LittleEndian.Uint64(b[:]) >> 11
	return float64(v) / (1 << 53)
}

// rollProbabilisticHouseKillLocked resolves a player hit against a House unit using memoryless
// fish-table RTP math: P(kill) = min(1.0, (budgetCents / payoutCents) * targetRTP).
// Multiplier cancels out identically between budgetCents and payoutCents, closing 1x->25x sniping.
func (r *SpacePiratesRoom) rollProbabilisticHouseKillLocked(
	target *Unit,
	hitPos Vec2,
	budgetCents float64,
	killerSeatIdx int8,
	killerMult uint8,
) bool {
	if target == nil || target.IsDestroyed || !target.IsHouse || budgetCents <= 0 {
		return false
	}

	mult := killerMult
	if mult == 0 {
		mult = 1
	}
	bounty1x := UnitCurrentBountyCents(target)
	payoutCents := bounty1x * int64(mult)
	if payoutCents <= 0 {
		return false
	}

	rtpBps := r.config.Ruleset.TargetRTPBps
	if rtpBps < 5000 || rtpBps > 9900 {
		rtpBps = 9200
	}
	targetRTP := float64(rtpBps) / 10000.0

	killProb := (budgetCents / float64(payoutCents)) * targetRTP
	if killProb > 1.0 {
		killProb = 1.0
	}

	if cryptoRandFloat64() < killProb {
		target.IsDestroyed = true
		r.handleUnitKilledLocked(target, killerSeatIdx, mult)
		return true
	}

	// Non-lethal hit: pulse cosmetic shield slightly so VfxEngine flashes reactive impact sparks
	applyCosmeticShieldPulse(target, hitPos)
	return false
}

func applyCosmeticShieldPulse(target *Unit, hitPos Vec2) {
	if target == nil || target.ShieldBase <= 0 {
		return
	}
	impactAngle := math.Atan2(hitPos.Y-target.Pos.Y, hitPos.X-target.Pos.X)
	rel := math.Mod(impactAngle-target.Angle+math.Pi*3, math.Pi*2) - math.Pi

	var shieldPtr *float64
	switch {
	case rel >= -math.Pi/4 && rel <= math.Pi/4:
		shieldPtr = &target.Shields.Front
	case rel > math.Pi/4 && rel < 3*math.Pi/4:
		shieldPtr = &target.Shields.Starboard
	case rel < -math.Pi/4 && rel > -3*math.Pi/4:
		shieldPtr = &target.Shields.Port
	default:
		shieldPtr = &target.Shields.Rear
	}

	drop := math.Max(target.ShieldBase*0.22, 120.0)
	floor := target.ShieldBase * 0.20
	if *shieldPtr-drop < floor {
		*shieldPtr = floor
	} else {
		*shieldPtr -= drop
	}
}

func (r *SpacePiratesRoom) regenCosmeticHouseShieldsLocked() {
	for _, u := range r.units {
		if u.IsDestroyed || !u.IsHouse || u.ShieldBase <= 0 {
			continue
		}
		step := u.ShieldBase * 0.03
		u.Shields.Front = math.Min(u.ShieldBase, u.Shields.Front+step)
		u.Shields.Rear = math.Min(u.ShieldBase, u.Shields.Rear+step)
		u.Shields.Port = math.Min(u.ShieldBase, u.Shields.Port+step)
		u.Shields.Starboard = math.Min(u.ShieldBase, u.Shields.Starboard+step)
	}
}

// detonateCryoShellLocked splits Cryo Flak wager budget into 50% immediate AoE burst
// (divided evenly across all House units in CryoRadius so multi-target hits never inflate RTP)
// and 50% lingering Cryo Cloud budget + 45% slow.
func (r *SpacePiratesRoom) detonateCryoShellLocked(p *Projectile, detPos Vec2) {
	radius := p.CryoRadius
	if radius <= 0 {
		radius = 85.0
	}
	burstDamage := p.Damage * 0.5
	cloudDamage := p.Damage - burstDamage
	burstBudget := p.ShotValueCents * 0.5
	cloudBudget := p.ShotValueCents - burstBudget

	if burstBudget > 0 {
		targets := make([]*Unit, 0, 8)
		for _, u := range r.units {
			if u.IsDestroyed || u.IsHouse == p.IsHouse || !u.IsHouse {
				continue
			}
			hitR := radius + shipCollisionRadius(u.UnitType, u.WeightClass)*0.5
			dx := u.Pos.X - detPos.X
			dy := u.Pos.Y - detPos.Y
			if dx*dx+dy*dy <= hitR*hitR {
				targets = append(targets, u)
			}
		}
		if len(targets) > 0 {
			perUnitBudget := burstBudget / float64(len(targets))
			for _, u := range targets {
				r.rollProbabilisticHouseKillLocked(u, detPos, perUnitBudget, p.SeatIndex, p.BetMultiplier)
			}
		}
	} else if burstDamage > 0 && p.IsHouse {
		for _, u := range r.units {
			if u.IsDestroyed || u.IsHouse == p.IsHouse {
				continue
			}
			hitR := radius + shipCollisionRadius(u.UnitType, u.WeightClass)*0.5
			dx := u.Pos.X - detPos.X
			dy := u.Pos.Y - detPos.Y
			if dx*dx+dy*dy <= hitR*hitR {
				if !u.IsHouse && p.ShooterUnitID != "" {
					u.LastAttackerID = p.ShooterUnitID
					u.LastAttackedTick = r.tick
				}
				if applyDirectionalDamage(u, detPos, burstDamage) {
					r.handleUnitKilledLocked(u, p.SeatIndex, p.BetMultiplier)
				}
			}
		}
	}

	r.world.SpawnCryoCloud(
		p.OwnerID, p.SeatIndex, detPos,
		radius, p.CryoDuration, p.CryoSlow, cloudDamage, cloudBudget, p.BetMultiplier,
	)
}

func (r *SpacePiratesRoom) stepCryoCloudsLocked() {
	for _, cl := range r.world.CryoClouds {
		if cl.RemainingBudgetCents <= 0 || cl.BudgetPerActiveTick <= 0 {
			continue
		}
		rSq := cl.Radius * cl.Radius
		inside := make([]*Unit, 0, 6)
		for _, u := range r.units {
			if u.IsDestroyed || !u.IsHouse {
				continue
			}
			dx := u.Pos.X - cl.Pos.X
			dy := u.Pos.Y - cl.Pos.Y
			if dx*dx+dy*dy <= rSq {
				inside = append(inside, u)
			}
		}
		if len(inside) == 0 {
			continue
		}
		tickBudget := math.Min(cl.RemainingBudgetCents, cl.BudgetPerActiveTick)
		cl.RemainingBudgetCents -= tickBudget
		perUnitBudget := tickBudget / float64(len(inside))
		for _, u := range inside {
			r.rollProbabilisticHouseKillLocked(u, cl.Pos, perUnitBudget, cl.SeatIndex, cl.BetMultiplier)
		}
	}
}

// applyDirectionalDamage applies shield-first then hull damage to the impacted quadrant.
// Returns true if this hit breached a hull quadrant and destroyed the unit.
func applyDirectionalDamage(target *Unit, hitPos Vec2, damage float64) bool {
	if target.IsDestroyed || damage <= 0 {
		return false
	}

	impactAngle := math.Atan2(hitPos.Y-target.Pos.Y, hitPos.X-target.Pos.X)
	rel := math.Mod(impactAngle-target.Angle+math.Pi*3, math.Pi*2) - math.Pi

	var shieldPtr, hullPtr *float64
	switch {
	case rel >= -math.Pi/4 && rel <= math.Pi/4:
		shieldPtr, hullPtr = &target.Shields.Front, &target.Hull.Front
	case rel > math.Pi/4 && rel < 3*math.Pi/4:
		shieldPtr, hullPtr = &target.Shields.Starboard, &target.Hull.Starboard
	case rel < -math.Pi/4 && rel > -3*math.Pi/4:
		shieldPtr, hullPtr = &target.Shields.Port, &target.Hull.Port
	default:
		shieldPtr, hullPtr = &target.Shields.Rear, &target.Hull.Rear
	}

	if *shieldPtr > 0 {
		if *shieldPtr >= damage {
			*shieldPtr -= damage
			damage = 0
		} else {
			damage -= *shieldPtr
			*shieldPtr = 0
		}
	}
	if damage > 0 {
		*hullPtr -= damage
		if *hullPtr < 0 {
			*hullPtr = 0
		}
	}

	if target.Hull.Front <= 0 || target.Hull.Rear <= 0 || target.Hull.Port <= 0 || target.Hull.Starboard <= 0 {
		target.IsDestroyed = true
		return true
	}
	return false
}

// handleUnitKilledLocked attributes last-hit bounties for House kills.
func (r *SpacePiratesRoom) handleUnitKilledLocked(victim *Unit, killerSeatIdx int8, killerMult uint8) {
	if !victim.IsHouse {
		return
	}

	// House unit destroyed: clear Boss flag if this was the Jackpot Boss
	if victim.IsBoss {
		r.bossActive = false
		r.bossID = ""
		r.bossEscapeTicksRemaining = 0
	}

	if killerSeatIdx < 0 || int(killerSeatIdx) >= MaxSeats {
		return
	}
	seat := &r.seats[killerSeatIdx]
	if !seat.Occupied {
		return
	}

	mult := killerMult
	if mult == 0 {
		mult = 1
	}
	bounty1x := UnitCurrentBountyCents(victim)
	payoutCents := bounty1x * int64(mult)
	if payoutCents <= 0 {
		return
	}

	seat.BalanceCents += payoutCents
	seat.TotalWon += payoutCents
	r.seatPendingOps[killerSeatIdx]++

	r.enqueueDBOp(dbWriteOp{
		kind:       dbOpAdjustWallet,
		seatIndex:  killerSeatIdx,
		sessionID:  seat.SessionID,
		playerID:   seat.PlayerID,
		deltaCents: payoutCents,
		entryType:  "KILL_PAYOUT",
		note:       fmt.Sprintf("Kill %s @ %dx", victim.UnitType, mult),
	})

	r.nextPayoutEventID++
	r.payoutBuffer = append(r.payoutBuffer, timedPayoutEvent{
		event: PayoutEvent{
			EventID:     r.nextPayoutEventID,
			SeatIndex:   killerSeatIdx,
			UnitType:    victim.UnitType,
			Pos:         victim.Pos,
			PayoutCents: payoutCents,
			Multiplier:  mult,
			WasBoss:     victim.IsBoss,
		},
		ttlTicks: payoutEventTTLTicks,
	})
}

func (r *SpacePiratesRoom) cleanupDestroyedLocked() {
	for id, u := range r.units {
		if u.IsDestroyed {
			if u.IsBoss && id == r.bossID {
				r.bossActive = false
				r.bossID = ""
				r.bossEscapeTicksRemaining = 0
			}
			delete(r.units, id)
		}
	}
}

func (r *SpacePiratesRoom) collectPayoutEventsLocked() []PayoutEvent {
	if len(r.payoutBuffer) == 0 {
		return nil
	}
	out := make([]PayoutEvent, 0, len(r.payoutBuffer))
	kept := r.payoutBuffer[:0]
	for _, item := range r.payoutBuffer {
		out = append(out, item.event)
		item.ttlTicks--
		if item.ttlTicks > 0 {
			kept = append(kept, item)
		}
	}
	r.payoutBuffer = kept
	return out
}

func clampFloat(v, minV, maxV float64) float64 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}
