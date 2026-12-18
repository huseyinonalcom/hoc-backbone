import type { AclLink, NodeValue } from "./types.js";

/**
 * Build a node value (RT1). Rejects a missing `effect` on
 * handler-bearing nodes. When the node has children, each child is
 * copied with this node prepended to its `aclChain`, recursively
 * through the subtree, so a value used under several parents gets
 * one stamped copy per parent (nodes are passed by value).
 */
export function defineNode(node: NodeValue): NodeValue {
  if (node.handler !== undefined && node.effect === undefined) {
    throw new TypeError(`backbone runtime: node ${JSON.stringify(node.id)} has a handler but no effect`);
  }
  if (node.children === undefined || node.children.length === 0) {
    return node;
  }
  const link: AclLink = { id: node.id, acl: node.acl };
  const stamp = (child: NodeValue): NodeValue => {
    const copy: NodeValue = {
      ...child,
      aclChain: [link, ...(child.aclChain ?? [])],
    };
    if (child.children !== undefined && child.children.length > 0) {
      copy.children = child.children.map(stamp);
    }
    return copy;
  };
  return { ...node, children: node.children.map(stamp) };
}
