// C interface of the Go core (core/cbridge), built as libmsccore.a by
// scripts/build.sh. The JSON formats are described in core/bridge/api.go.
//
// Every returned string is allocated by the library; release it with
// MSC_Free. All functions may be called from any thread; MSC_Call and
// MSC_NextEvents may block and must not run on the main thread.

#ifndef MSCCORE_H
#define MSCCORE_H

#ifdef __cplusplus
extern "C" {
#endif

char *MSC_Init(const char *paramsJSON);
char *MSC_Call(const char *requestJSON);
char *MSC_NextEvents(int timeoutMs);
void MSC_Free(char *p);

// Copies the desktop picture of a Remote Desktop session (after an
// "rdpFrame" event) into dst: width*height pixels of 4 bytes, B G R A, rows
// top-down. Returns 1 when copied, 0 when the session has no picture, -1
// when dstLen is less than width*height*4 (nothing copied; grow dst and call
// again). *width and *height are set unless it returns 0.
int MSC_RDPFrame(const char *sessionID, unsigned char *dst, int dstLen, int *width, int *height);

#ifdef __cplusplus
}
#endif

#endif
