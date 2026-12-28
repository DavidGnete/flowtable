import { redirect } from "next/navigation";

// /panel/lugares no tiene lista propia: está en /panel ("Tus lugares y eventos").
export default function Page() {
  redirect("/panel");
}
