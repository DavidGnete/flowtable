"use client";

import { StatusScreen } from "@/components/catalog/StatusScreen";
import { Button } from "@/components/ui";
import { OfflineIcon } from "@/components/ui/icons";

// La API no respondió o falló. Se puede reintentar sin recargar.
export default function CatalogError({ retry }: { error: unknown; retry: () => void }) {
  return (
    <StatusScreen
      icon={<OfflineIcon />}
      title="No pudimos cargar el catálogo"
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
