import { useNavigate } from "react-router-dom";
import { SideNavSection, ThemeAppearancePicker } from "@luixtech/ui";

export function Appearance() {
  const navigate = useNavigate();

  return (
    <SideNavSection
      title="Appearance"
      description="Customize the appearance of the application."
      onBack={() => navigate("/account")}
    >
      <ThemeAppearancePicker />
    </SideNavSection>
  );
}
