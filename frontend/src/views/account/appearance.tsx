import { SideNavSection, ThemeAppearancePicker } from "@luixtech/ui";

export function Appearance() {
  return (
    <SideNavSection
      title="Appearance"
      description="Customize the appearance of the application."
    >
      <ThemeAppearancePicker />
    </SideNavSection>
  );
}
