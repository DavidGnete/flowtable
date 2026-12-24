import Link from "next/link";

import { buttonClasses, EmptyState } from "@/components/ui";

export default function StoreNotFound() {
  return (
    <EmptyState
      className="mt-8"
      title="No encontramos ese local"
      description="Puede que el enlace esté mal escrito. Elige uno de tus locales."
      action={
        <Link href="/panel" className={buttonClasses()}>
          Ver mis locales
        </Link>
      }
    />
  );
}
