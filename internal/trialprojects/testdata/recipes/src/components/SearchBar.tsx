interface Props {
  value: string;
  onChange: (value: string) => void;
}

export function SearchBar({ value, onChange }: Props) {
  return (
    <div className="search">
      <label htmlFor="search">Найти рецепт</label>
      <input
        id="search"
        type="search"
        value={value}
        placeholder="борщ, творог…"
        onChange={(event) => onChange(event.target.value)}
      />
    </div>
  );
}
