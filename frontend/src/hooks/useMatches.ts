import { useEffect, useState } from "react";

// useMatches reports whether a media query matches now, following changes
// (e.g. a window resized past a size limit).
export function useMatches(query: string): boolean {
  const [matches, setMatches] = useState(() => window.matchMedia(query).matches);
  useEffect(() => {
    const list = window.matchMedia(query);
    const follow = () => {
      setMatches(list.matches);
    };
    follow();
    list.addEventListener("change", follow);
    return () => {
      list.removeEventListener("change", follow);
    };
  }, [query]);
  return matches;
}
