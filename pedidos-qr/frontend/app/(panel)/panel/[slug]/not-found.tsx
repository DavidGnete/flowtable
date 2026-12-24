import Link from "next/link";

export default function StoreNotFound() {
  return (
    <div className="flex flex-col items-start gap-3 py-8">
      <h1 className="text-2xl font-bold">No encontramos ese local</h1>
      <Link href="/panel" className="inline-flex min-h-11 items-center underline">
        Ver mis locales
      </Link>
    </div>
  );
}
