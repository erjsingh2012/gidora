/** The first ID of an uploaded picture; lower IDs are the fixed drawings. */
export const firstUpload = 10000

/** Where an uploaded picture of an issue type or priority is shown. It is drawn 20 pixels
 * high; 48 keeps it sharp on dense screens. */
export function uploadedPicture(kind: 'issuetype' | 'priority', id?: number) {
  return id !== undefined && id >= firstUpload ? `/rest/api/3/universal_avatar/view/type/${kind}/avatar/${id}?size=large` : undefined
}
