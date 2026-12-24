import { StatusScreen } from "@/components/catalog/StatusScreen";
import { AlertIcon } from "@/components/ui/icons";

// QR inválido: no existe, lo regeneraron o el local no está activo.
// Sin tema: no sabemos de qué local es.
export default function QRNotFound() {
  return (
    <StatusScreen icon={<AlertIcon />} title="Este código QR no funciona">
      Puede que lo hayan cambiado o que ya no esté activo. Pide ayuda a alguien del local para que
      te den el código correcto.
    </StatusScreen>
  );
}
