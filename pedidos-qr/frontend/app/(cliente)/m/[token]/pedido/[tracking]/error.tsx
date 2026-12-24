"use client";

import { StatusScreen } from "@/components/catalog/StatusScreen";
import { Button } from "@/components/ui";
import { OfflineIcon } from "@/components/ui/icons";

// La API no respondió o falló al cargar el seguimiento. Se puede reintentar.
export default function TrackingError({ retry }: { error: unknown; retry: () => void }) {
  return (
    <StatusScreen
      icon={<OfflineIcon />}
      title="No pudimos cargar tu pedido"
      action={
        <Button size="lg" fullWidth onClick={() => retry()}>
          Intentar de nuevo
        </Button>
      }
    >
      Revisa tu conexión a internet e intenta de nuevo.
    </StatusScreen>
  );
}
