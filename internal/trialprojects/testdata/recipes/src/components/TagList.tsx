interface Props {
  tags: string[];
  chosen: string[];
  onToggle: (tag: string) => void;
}

export function TagList({ tags, chosen, onToggle }: Props) {
  if (tags.length === 0) {
    return null;
  }
  return (
    <div className="tags" role="group" aria-label="Метки">
      {tags.map((tag) => (
        <button
          key={tag}
          type="button"
          className="tag"
          aria-pressed={chosen.includes(tag)}
          onClick={() => onToggle(tag)}
        >
          {tag}
        </button>
      ))}
    </div>
  );
}
