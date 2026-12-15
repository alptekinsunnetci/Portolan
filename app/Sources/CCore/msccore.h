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

#ifdef __cplusplus
}
#endif

#endif
