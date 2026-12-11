/** A '/'-separated path inside a resource, its folders dimmed so the file name stands out. */
export function FilePath({ name }: { name: string }) {
  const cut = name.lastIndexOf('/') + 1;
  return (
    <>
      {cut > 0 && <span className="text-subtle-foreground">{name.slice(0, cut)}</span>}
      {name.slice(cut)}
    </>
  );
}
