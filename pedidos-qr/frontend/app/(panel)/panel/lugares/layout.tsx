import { PanelFrame } from "@/components/editor/PanelFrame";

export default function Layout({ children }: LayoutProps<"/panel/lugares">) {
  return <PanelFrame>{children}</PanelFrame>;
}
