import { ThemeAppearancePicker } from "@luixtech/ui";
import { AccountSection } from "./section";

export function Appearance() {
  return (
    <AccountSection
      title="Appearance"
      description="Customize the appearance of the application."
    >
      <ThemeAppearancePicker description="Applies to this browser." />
    </AccountSection>
  );
}
