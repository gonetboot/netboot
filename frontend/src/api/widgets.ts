import client from "@/api/client";
import type { Page, Widget, WidgetRequest } from "@/types/api";

// One module per API resource, one function per endpoint. Views call these and
// never call the client directly, so an endpoint's path and shape are written
// down in exactly one place.

export async function listWidgets(params: { search?: string; limit?: number; offset?: number } = {}): Promise<Page<Widget>> {
  const { data } = await client.get<Page<Widget>>("/api/v1/widgets", { params });
  return data;
}

export async function getWidget(id: number): Promise<Widget> {
  const { data } = await client.get<Widget>(`/api/v1/widgets/${id}`);
  return data;
}

export async function createWidget(body: WidgetRequest): Promise<Widget> {
  const { data } = await client.post<Widget>("/api/v1/widgets", body);
  return data;
}

export async function updateWidget(id: number, body: WidgetRequest): Promise<Widget> {
  const { data } = await client.put<Widget>(`/api/v1/widgets/${id}`, body);
  return data;
}

export async function deleteWidget(id: number): Promise<void> {
  await client.delete(`/api/v1/widgets/${id}`);
}
