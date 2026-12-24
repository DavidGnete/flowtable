import { Suspense } from "react";

import { HomeScreen } from "@/components/panel/HomeScreen";
import { SlugPage } from "@/components/panel/SlugPage";
import { Loading } from "@/components/panel/feedback";

export default function StoreHomePage({ params }: PageProps<"/panel/[slug]">) {
  return (
    <Suspense fallback={<Loading />}>
      <SlugPage params={params} Screen={HomeScreen} />
    </Suspense>
  );
}
