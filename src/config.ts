// Frontend server endpoints read from Vite environment variables (.env.local / .env).
// Defaults to local laptop dev backend on 127.0.0.1:8080.
// See .env.example to switch between local laptop dev and Raspberry Pi deployment.
export const SERVER_HOST = (import.meta.env.VITE_SERVER_HOST as string | undefined) || '127.0.0.1';
export const SERVER_PORT = (import.meta.env.VITE_SERVER_PORT as string | undefined) || '8080';

export const API_BASE_URL =
  (import.meta.env.VITE_API_BASE_URL as string | undefined) ||
  `http://${SERVER_HOST}:${SERVER_PORT}`;

export const WS_BASE_URL =
  (import.meta.env.VITE_WS_BASE_URL as string | undefined) ||
  `ws://${SERVER_HOST}:${SERVER_PORT}`;
