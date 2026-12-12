import { nanoid } from "nanoid";
import type { CanvasConnection, CanvasNodeData } from "@/types/canvas";

export const CONFIG_REFERENCE_PATTERN = /@\[node:([^\]]+)\]/g;

export type CanvasClipboard = {
    projectId: string;
    nodes: CanvasNodeData[];
    connections: CanvasConnection[];
};

export function createCanvasClipboard(projectId: string, nodes: CanvasNodeData[], connections: CanvasConnection[]): CanvasClipboard {
    const selectedIds = new Set(nodes.map((node) => node.id));
    const copies = nodes.map((node) => {
        const metadata = node.metadata ? { ...node.metadata } : undefined;
        // 副本保留已落地的素材，但不能继续查询原节点的生成任务。
        if (metadata?.images?.some((image) => image.status === "loading")) {
            metadata.images = metadata.images.map((image) => {
                if (image.status !== "loading") return image;
                const copy = { ...image };
                copy.status = image.content || image.storageKey ? "success" : "idle";
                delete copy.errorDetails;
                return copy;
            });
        }
        if (metadata?.texts?.some((text) => text.status === "loading")) {
            metadata.texts = metadata.texts.map((text) => {
                if (text.status !== "loading") return text;
                const copy = { ...text, status: "idle" as const };
                delete copy.errorDetails;
                return copy;
            });
        }
        if (metadata?.status === "loading") {
            const primary = metadata.images?.find((image) => image.id === metadata.primaryImageId)
                ?? metadata.texts?.find((text) => text.id === metadata.primaryTextId)
                ?? metadata.images?.[0] ?? metadata.texts?.[0];
            metadata.status = primary?.status ?? (metadata.storageKey || metadata.content ? "success" : "idle");
            if (primary?.status === "error") metadata.errorDetails = primary.errorDetails;
            else delete metadata.errorDetails;
        }
        if (metadata?.videoTaskId || metadata?.videoTaskProvider) {
            delete metadata.videoTaskId;
            delete metadata.videoTaskProvider;
        }
        return { ...node, position: { ...node.position }, metadata };
    });

    return {
        projectId,
        nodes: copies,
        connections: connections.filter((connection) => selectedIds.has(connection.toNodeId)).map((connection) => ({ ...connection })),
    };
}

export function cloneCanvasClipboardForPaste(clipboard: CanvasClipboard) {
    const idMap = new Map(clipboard.nodes.map((node) => [node.id, nanoid()]));
    const nodes = clipboard.nodes.map((source) => {
        const metadata = source.metadata ? { ...source.metadata } : undefined;
        if (metadata?.groupId) metadata.groupId = idMap.get(metadata.groupId);
        if (metadata) {
            for (const field of ["composerContent", "prompt"] as const) {
                const content = metadata[field];
                if (!content) continue;
                metadata[field] = content.replace(CONFIG_REFERENCE_PATTERN, (reference, id: string) => {
                    const copiedId = idMap.get(id);
                    return copiedId ? `@[node:${copiedId}]` : reference;
                });
            }
        }
        const id = idMap.get(source.id)!;
        return {
            ...source,
            id,
            title: source.title.endsWith(" Copy") ? source.title : `${source.title} Copy`,
            position: { ...source.position },
            metadata,
        };
    });
    const connections = clipboard.connections.map((connection) => ({
        ...connection,
        id: nanoid(),
        fromNodeId: idMap.get(connection.fromNodeId) ?? connection.fromNodeId,
        toNodeId: idMap.get(connection.toNodeId)!,
    }));

    return { nodes, connections };
}
