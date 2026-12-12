import { describe, expect, it } from "vitest";
import { CanvasNodeType, type CanvasNodeData } from "@/types/canvas";
import { cloneCanvasClipboardForPaste, createCanvasClipboard } from "@/lib/canvas/canvas-clipboard";

function makeNode(id: string, overrides: Partial<CanvasNodeData> = {}): CanvasNodeData {
    return {
        id,
        type: CanvasNodeType.Text,
        title: id,
        position: { x: 10, y: 20 },
        width: 160,
        height: 120,
        ...overrides,
    };
}

describe("canvas clipboard compatibility", () => {
    it("copies a selection without retaining active generation work", () => {
        const image = makeNode("image-1", {
            type: CanvasNodeType.Image,
            metadata: {
                status: "loading",
                errorDetails: "stale task",
                images: [{ id: "slot-1", status: "loading", errorDetails: "stale task", content: "", naturalWidth: 0, naturalHeight: 0, bytes: 0, mimeType: "image/png" }],
            },
        });
        const video = makeNode("video-1", {
            type: CanvasNodeType.Video,
            metadata: { status: "loading", videoTaskId: "upstream-task", videoTaskProvider: "openai" },
        });

        const clipboard = createCanvasClipboard("project-a", [image, video], []);

        expect(clipboard.projectId).toBe("project-a");
        expect(clipboard.nodes[0].metadata).toMatchObject({ status: "idle", images: [{ status: "idle" }] });
        expect(clipboard.nodes[0].metadata?.errorDetails).toBeUndefined();
        expect(clipboard.nodes[0].metadata?.images?.[0].errorDetails).toBeUndefined();
        expect(clipboard.nodes[1].metadata).toMatchObject({ status: "idle" });
        expect(clipboard.nodes[1].metadata?.videoTaskId).toBeUndefined();
        expect(clipboard.nodes[1].metadata?.videoTaskProvider).toBeUndefined();
        expect(video.metadata?.videoTaskId).toBe("upstream-task");
    });

    it("重复粘贴已有素材时不恢复原任务，也不把副本挂在未复制的组下", () => {
        const node = makeNode("video", { type: CanvasNodeType.Video, metadata: {
            status: "loading", storageKey: "video:stored", videoTaskId: "pending", groupId: "original-group",
        } });
        const clipboard = createCanvasClipboard("project-a", [node], []);
        const [first, second] = [cloneCanvasClipboardForPaste(clipboard), cloneCanvasClipboardForPaste(clipboard)];
        expect(first.nodes[0].id).not.toBe(second.nodes[0].id);
        expect(first.nodes[0].metadata).toMatchObject({ status: "success", storageKey: "video:stored" });
        expect(second.nodes[0].metadata?.groupId).toBeUndefined();
        expect(second.nodes[0].metadata?.videoTaskId).toBeUndefined();
        expect(node.metadata).toMatchObject({ status: "loading", videoTaskId: "pending", groupId: "original-group" });
    });

    it("remaps copied group membership, connections, and internal prompt references only", () => {
        const group = makeNode("group-1", { type: CanvasNodeType.Group });
        const source = makeNode("image-1", { type: CanvasNodeType.Image, metadata: { groupId: "group-1" } });
        const prompt = makeNode("text-1", {
            metadata: { composerContent: "Use @[node:image-1] with @[node:external-node]" },
        });
        const clipboard = createCanvasClipboard("project-a", [group, source, prompt], [{ id: "connection-1", fromNodeId: "image-1", toNodeId: "text-1" }]);
        const pasted = cloneCanvasClipboardForPaste(clipboard);
        const ids = new Map(clipboard.nodes.map((node, index) => [node.id, pasted.nodes[index].id]));

        expect(pasted.nodes.map((node) => node.id)).not.toEqual(clipboard.nodes.map((node) => node.id));
        expect(pasted.nodes[1].metadata?.groupId).toBe(ids.get("group-1"));
        expect(pasted.nodes[2].metadata?.composerContent).toBe(`Use @[node:${ids.get("image-1")}] with @[node:external-node]`);
        expect(pasted.connections).toHaveLength(1);
        expect(pasted.connections[0]).toMatchObject({ fromNodeId: ids.get("image-1"), toNodeId: ids.get("text-1") });
        expect(pasted.connections[0].id).not.toBe("connection-1");
        expect(clipboard.nodes[2].metadata?.composerContent).toBe("Use @[node:image-1] with @[node:external-node]");
    });
});
