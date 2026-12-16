export type Functionality = {
  id: string;
  handler: () => void;
};

export function defineFunctionality(p: Functionality): Functionality {
  return p;
}
