import { StatusScreen } from "@/components/catalog/StatusScreen";
import { InfoIcon } from "@/components/ui/icons";

// El enlace de seguimiento no existe. Sin tema: no sabemos de qué local es.
export default function TrackingNotFound() {
  return (
    <StatusScreen icon={<InfoIcon />} title="No encontramos este pedido">
      Revisa que el enlace esté completo. Si hiciste un pedido y no lo ves, pregunta en la caja con
      tu nombre.
    </StatusScreen>
  );
}
