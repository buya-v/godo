import { render, screen, fireEvent } from "@testing-library/react";
import FormView from "./FormView";

describe("FormView", () => {
  it("should render the form", () => {
    render(<FormView />);
    expect(screen.getByText("Form")).toBeInTheDocument();
  });

  it("should save the form", () => {
    render(<FormView />);
    const saveButton = screen.getByText("Save");
    fireEvent.click(saveButton);
    expect(screen.getByText("Form saved")).toBeInTheDocument();
  });

  it("should discard and restore the form", () => {
    render(<FormView />);
    const discardButton = screen.getByText("Discard");
    fireEvent.click(discardButton);
    expect(screen.getByText("Form discarded")).toBeInTheDocument();
  });

  it("should sticky position the form in the scrolling container", () => {
    render(<FormView />);
    const formContainer = screen.getByTestId("form-container");
    expect(formContainer).toHaveStyle("position: sticky");
  });

  it("should render the status pipeline", () => {
    render(<FormView />);
    expect(screen.getByText("Status Pipeline")).toBeInTheDocument();
  });
});
