"use client";

// Pitido de la caja, generado con Web Audio (sin archivos de audio). El
// navegador solo deja sonar después de un clic: por eso existe el botón
// "Activar sonido y empezar turno".

type AudioCtor = typeof AudioContext;

let ctx: AudioContext | null = null;

function audioClass(): AudioCtor | null {
  if (typeof window === "undefined") return null;
  const w = window as unknown as { AudioContext?: AudioCtor; webkitAudioContext?: AudioCtor };
  return w.AudioContext ?? w.webkitAudioContext ?? null;
}

/** Llamar dentro de un clic. Devuelve false si el navegador no tiene sonido. */
export async function enableSound(): Promise<boolean> {
  const Ctor = audioClass();
  if (!Ctor) return false;
  ctx ??= new Ctor();
  try {
    await ctx.resume();
  } catch {
    return false;
  }
  return ctx.state === "running";
}

/** Dos tonos cortos. No hace nada si el sonido no está activo. */
export function beep(): void {
  if (!ctx || ctx.state !== "running") return;
  const start = ctx.currentTime;
  [880, 1320].forEach((freq, i) => {
    const c = ctx as AudioContext;
    const osc = c.createOscillator();
    const gain = c.createGain();
    const t = start + i * 0.2;
    osc.type = "sine";
    osc.frequency.value = freq;
    gain.gain.setValueAtTime(0.0001, t);
    gain.gain.exponentialRampToValueAtTime(0.4, t + 0.02);
    gain.gain.exponentialRampToValueAtTime(0.0001, t + 0.18);
    osc.connect(gain).connect(c.destination);
    osc.start(t);
    osc.stop(t + 0.2);
  });
}
