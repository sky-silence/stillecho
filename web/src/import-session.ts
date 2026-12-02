export function createImportSession() {
  let revision = 0;
  return {
    get revision() { return revision; },
    select() { revision += 1; return revision; },
    isCurrent(candidate: number) { return candidate === revision; },
  };
}
