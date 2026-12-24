import type { Metadata } from "next";
import { Suspense } from "react";

import { SlugPage } from "@/components/panel/SlugPage";
import { Loading } from "@/components/panel/feedback";
import { OnboardingGuide } from "@/components/panel/onboarding/OnboardingGuide";

export const metadata: Metadata = { title: "Configura tu local" };

export default function SetupGuidePage({ params }: PageProps<"/panel/[slug]/empezar">) {
  return (
    <Suspense fallback={<Loading />}>
      <SlugPage params={params} Screen={OnboardingGuide} />
    </Suspense>
  );
}
