// Copiar al portapapeles también en el celular. navigator.clipboard solo
// existe en contextos seguros (HTTPS o localhost): un celular que entra por
// http://192.168… en la red local usa el método antiguo con un <textarea>.

type ClipboardEnv = {
  clipboard?: { writeText(text: string): Promise<void> } | undefined;
  secure: boolean;
  /** Copia con document.execCommand("copy"); devuelve si funcionó. */
  legacyCopy: (text: string) => boolean;
};

export async function copyWith(text: string, env: ClipboardEnv): Promise<boolean> {
  if (env.secure && env.clipboard) {
    try {
      await env.clipboard.writeText(text);
      return true;
    } catch {
      // permiso negado o documento sin foco: probamos el método antiguo
    }
  }
  return env.legacyCopy(text);
}

function legacyCopy(text: string): boolean {
  const area = document.createElement("textarea");
  area.value = text;
  area.setAttribute("readonly", "");
  // Fuera de la vista y con letra de 16 px para que iOS no haga zoom.
  area.style.cssText = "position:fixed;top:0;left:-9999px;opacity:0;font-size:16px";
  // Dentro del <dialog> abierto si lo hay: fuera de él, el modal no deja seleccionar.
  const host = document.querySelector("dialog[open]") ?? document.body;
  host.appendChild(area);
  area.select();
  area.setSelectionRange(0, text.length);
  let ok = false;
  try {
    ok = document.execCommand("copy");
  } catch {
    ok = false;
  }
  area.remove();
  return ok;
}

export function copyText(text: string): Promise<boolean> {
  return copyWith(text, {
    clipboard: typeof navigator !== "undefined" ? navigator.clipboard : undefined,
    secure: typeof window !== "undefined" && window.isSecureContext,
    legacyCopy,
  });
}
