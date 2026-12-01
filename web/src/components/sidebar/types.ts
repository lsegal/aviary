import type { Component } from "vue";

/** One entry of a sidebar item's "…" menu; danger entries delete or clear. */
export interface SidebarItemAction {
	key: string;
	label: string;
	/** Overrides the icon picked from the action's key and danger flag. */
	icon?: Component;
	danger?: boolean;
	disabled?: boolean;
	title?: string;
}

/** Edit and Delete, the "…" menu of files. */
export function editDeleteActions(
	editLabel: string,
	options: { locked?: boolean; lockedTitle?: string } = {},
): SidebarItemAction[] {
	const { locked = false, lockedTitle } = options;
	return [
		{
			key: "edit",
			label: editLabel,
			disabled: locked,
			title: locked ? lockedTitle : undefined,
		},
		{
			key: "delete",
			label: "Delete",
			danger: true,
			disabled: locked,
			title: locked ? lockedTitle : undefined,
		},
	];
}

/** A reorderable sidebar row's part (#2102): the attributes that make its
 * link the drag handle, its Move up, Move down and Reset order actions, and
 * their handler, which returns whether it handled the action. */
export interface SidebarRowOrder {
	handle: Record<string, unknown>;
	actions: SidebarItemAction[];
	select(key: string): boolean;
}

/** actions with order's ahead of the delete or clear ones. */
export function withOrderActions(
	actions: SidebarItemAction[],
	order?: SidebarRowOrder,
): SidebarItemAction[] {
	if (!order) return actions;
	const at = actions.findIndex((a) => a.danger);
	if (at < 0) return [...actions, ...order.actions];
	return [...actions.slice(0, at), ...order.actions, ...actions.slice(at)];
}
