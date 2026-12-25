import { useQuery } from "@tanstack/react-query";
import { Link, matchPath } from "react-router-dom";
import { Button } from "@luixtech/ui";
import { ArrowLeftIcon as ArrowLeftLinear } from "@solar-icons/react/linear";
import { connectionsQuery } from "@/lib/databases";
import { readLastPlace } from "@/lib/last-place";

/** Leads back to where the user was, with the same tab open. */
export function BackLink() {
  const { data: connections } = useQuery(connectionsQuery);
  const place = readLastPlace();
  // The address contains the key encoded, or as typed by the user.
  const key = matchPath("/c/:key", place.split("?")[0])?.params.key;
  const connection = connections?.find(
    (c) => c.key === key || encodeURIComponent(c.key) === key,
  );

  return (
    <Button
      asChild
      variant="ghost"
      size="sm"
      className="-ml-2 max-w-full text-muted-foreground"
    >
      <Link to={connection ? place : "/"}>
        <ArrowLeftLinear size={16} />
        <span className="truncate">
          Back to {connection ? connection.name : "Connections"}
        </span>
      </Link>
    </Button>
  );
}
