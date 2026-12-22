import { http } from "@/services/api/request";

export type CanvasAPIToken = {
    id: string;
    name: string;
    tokenPrefix: string;
    scopes: string[];
    lastUsedAt?: string;
    expiresAt?: string;
    createdAt: string;
};

export type CanvasAPITokenCreated = {
    token: string;
    tokenInfo: CanvasAPIToken;
};

export function listCanvasAPITokens(signal?: AbortSignal) {
    return http.get<{ tokens: CanvasAPIToken[] }>("/api-tokens", { signal });
}

export function createCanvasAPIToken(input: { name: string; expiresInDays: number }) {
    return http.post<CanvasAPITokenCreated>("/api-tokens", input);
}

export function revokeCanvasAPIToken(tokenId: string) {
    return http.delete<{ deleted: boolean }>(`/api-tokens/${encodeURIComponent(tokenId)}`);
}