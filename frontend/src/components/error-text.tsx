import { Button, getErrorMessage } from "@luixtech/ui";

interface ErrorTextProps {
  error: unknown;
  onRetry?: () => void;
}

export function ErrorText({ error, onRetry }: ErrorTextProps) {
  return (
    <div role="alert" className="space-y-3 p-4">
      <p className="text-sm break-words whitespace-pre-wrap text-rose-500">
        {getErrorMessage(error, "Something went wrong.")}
      </p>
      {onRetry && (
        <Button variant="outline" size="sm" onClick={onRetry}>
          Try again
        </Button>
      )}
    </div>
  );
}
