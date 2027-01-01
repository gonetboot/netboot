// SPDX-License-Identifier: Apache-2.0

// leave has the browser load another address, as if somebody had typed it in. What is on this page is gone then.
export const leave = (address: string): void => location.assign(address);
