// src/components/common/radarRenderer.ts
// Shared 2D Tactical Radar rendering module used across Basic Match, Unit Testing Sandbox, and 20v20 TDM.
import { drawEnvObjectsOnRadar, RenderableEnvObject } from '../../utils/envRenderer';

export const RADAR_REDRAW_INTERVAL_MS = 80; // ~12Hz 2D radar redraw

export type RadarUnitAffiliation = 'controlled' | 'friendly' | 'enemy';

export interface RadarUnit {
  x: number;
  y: number;
  weightClass: number;
  affiliation: RadarUnitAffiliation;
  unitClass?: string;
  sensorRange?: number;
}

export interface RadarResourceNode {
  x: number;
  y: number;
  color: string;
  depleted?: boolean;
}

export interface RadarWreck {
  x: number;
  y: number;
  hasPremadeAmmo?: boolean;
}

export interface RadarCameraRect {
  centerX: number;
  centerY: number;
  viewWidth: number;
  viewHeight: number;
  zoom: number;
}

export interface RadarColorPalette {
  controlled: string;
  friendly: string;
  enemy: string;
}

export interface RadarRenderOptions {
  mapWidth: number;
  mapHeight: number;
  units: RadarUnit[];
  envObjects?: RenderableEnvObject[];
  resourceNodes?: RadarResourceNode[];
  wrecks?: RadarWreck[];
  camera: RadarCameraRect;
  unitShapeMode?: 'weight-symbols' | 'dots';
  showReconBubbles?: boolean;
  borderColor?: string;
  colors?: RadarColorPalette;
}

const DEFAULT_COLORS: RadarColorPalette = {
  controlled: '#38bdf8',
  friendly: '#22c55e',
  enemy: '#ef4444',
};

/**
 * Renders the shared tactical minimap onto a 2D radar canvas context:
 *   1. Dark tactical backdrop + accent border
 *   2. Optional friendly Recon Probe / extended sensor bubbles
 *   3. Universal environmental celestial objects (via drawEnvObjectsOnRadar)
 *   4. Optional discovered resource nodes & battlefield salvage wrecks
 *   5. Units as weight-class geometric symbols (1W-5W) or compact dots
 *   6. Active camera viewport frame rectangle
 */
export function renderTacticalRadar(
  ctx: CanvasRenderingContext2D,
  rw: number,
  rh: number,
  options: RadarRenderOptions
): void {
  const {
    mapWidth,
    mapHeight,
    units,
    envObjects,
    resourceNodes,
    wrecks,
    camera,
    unitShapeMode = 'weight-symbols',
    showReconBubbles = true,
    borderColor = 'rgba(34, 211, 238, 0.45)',
    colors = DEFAULT_COLORS,
  } = options;

  if (mapWidth <= 0 || mapHeight <= 0 || rw <= 0 || rh <= 0) return;

  const scaleX = rw / mapWidth;
  const scaleY = rh / mapHeight;

  // 1. Backdrop & border
  ctx.fillStyle = 'rgba(5, 8, 17, 0.95)';
  ctx.fillRect(0, 0, rw, rh);
  ctx.strokeStyle = borderColor;
  ctx.lineWidth = 1.5;
  ctx.strokeRect(0, 0, rw, rh);

  // 2. Friendly Recon Probe / extended sensor bubbles
  if (showReconBubbles) {
    for (let i = 0; i < units.length; i++) {
      const u = units[i];
      if (u.affiliation === 'enemy') continue;
      if (u.unitClass !== 'recon_probe') continue;
      const sensorRange = u.sensorRange ?? 0;
      if (sensorRange <= 0) continue;

      const rx = u.x * scaleX;
      const ry = u.y * scaleY;
      const radiusPixels = sensorRange * scaleX;

      ctx.beginPath();
      ctx.arc(rx, ry, radiusPixels, 0, Math.PI * 2);
      ctx.fillStyle = 'rgba(0, 243, 255, 0.04)';
      ctx.fill();
      ctx.strokeStyle = 'rgba(0, 243, 255, 0.25)';
      ctx.lineWidth = 0.75;
      ctx.stroke();
    }
  }

  // 3. Universal Environmental Structures
  if (envObjects && envObjects.length > 0) {
    drawEnvObjectsOnRadar(ctx, envObjects, scaleX, scaleY);
  }

  // 4. Discovered Resource Nodes (subtle mineral pips)
  if (resourceNodes && resourceNodes.length > 0) {
    for (let i = 0; i < resourceNodes.length; i++) {
      const rn = resourceNodes[i];
      const rx = rn.x * scaleX;
      const ry = rn.y * scaleY;
      ctx.beginPath();
      ctx.arc(rx, ry, 2.2, 0, Math.PI * 2);
      ctx.fillStyle = rn.depleted ? 'rgba(100, 116, 139, 0.35)' : rn.color;
      ctx.fill();
    }
  }

  // 5. Battlefield Salvage Wrecks (gold pips for intact pre-made ammo crates)
  if (wrecks && wrecks.length > 0) {
    for (let i = 0; i < wrecks.length; i++) {
      const wf = wrecks[i];
      const rx = wf.x * scaleX;
      const ry = wf.y * scaleY;
      ctx.fillStyle = wf.hasPremadeAmmo ? '#facc15' : 'rgba(148, 163, 184, 0.6)';
      ctx.fillRect(rx - 1.5, ry - 1.5, 3, 3);
    }
  }

  // 6. Units (weight-class geometric symbols or dots)
  for (let i = 0; i < units.length; i++) {
    const u = units[i];
    const rx = u.x * scaleX;
    const ry = u.y * scaleY;
    const weight = u.weightClass || 1;
    const baseColor =
      u.affiliation === 'controlled'
        ? colors.controlled
        : u.affiliation === 'friendly'
        ? colors.friendly
        : colors.enemy;

    ctx.fillStyle = baseColor;
    ctx.strokeStyle = baseColor;
    ctx.lineWidth = 1;
    ctx.beginPath();

    if (unitShapeMode === 'dots') {
      const r = u.affiliation === 'controlled' ? 3.5 : weight >= 3 ? 2.5 : 1.8;
      ctx.arc(rx, ry, r, 0, Math.PI * 2);
      ctx.fill();
    } else if (weight <= 1) {
      // 1W: Triangle
      ctx.moveTo(rx, ry - 3.5);
      ctx.lineTo(rx - 3, ry + 3);
      ctx.lineTo(rx + 3, ry + 3);
      ctx.closePath();
      ctx.fill();
    } else if (weight === 2) {
      // 2W: Circle
      ctx.arc(rx, ry, 2.5, 0, Math.PI * 2);
      ctx.fill();
    } else if (weight === 3) {
      // 3W: Filled Square
      ctx.rect(rx - 2.5, ry - 2.5, 5, 5);
      ctx.fill();
    } else if (weight === 4) {
      // 4W: Diamond
      ctx.moveTo(rx, ry - 4);
      ctx.lineTo(rx + 3.5, ry);
      ctx.lineTo(rx, ry + 4);
      ctx.lineTo(rx - 3.5, ry);
      ctx.closePath();
      ctx.fill();
    } else {
      // 5W: Hollow Capital Square
      ctx.rect(rx - 4, ry - 4, 8, 8);
      ctx.stroke();
    }
  }

  // 7. Camera Viewport Rectangle
  const safeZoom = camera.zoom > 0 ? camera.zoom : 1;
  const camViewW = (camera.viewWidth / safeZoom) * scaleX;
  const camViewH = (camera.viewHeight / safeZoom) * scaleY;
  const camViewX = camera.centerX * scaleX - camViewW / 2;
  const camViewY = camera.centerY * scaleY - camViewH / 2;
  ctx.strokeStyle = 'rgba(251, 191, 36, 0.55)';
  ctx.lineWidth = 1;
  ctx.strokeRect(camViewX, camViewY, camViewW, camViewH);
}
