import { PanelFrame } from "@/components/editor/PanelFrame";

export default function Layout({ children }: LayoutProps<"/panel/eventos">) {
  return <PanelFrame>{children}</PanelFrame>;
}
