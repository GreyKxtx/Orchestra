#include <stdint.h>
#include <stddef.h>
#include "_cgo_export.h"

#ifdef _WIN32

#include <errno.h>
#include <process.h>
#include <windows.h>

static unsigned __stdcall treeparse_thread(void *call) {
	treeparseCall((uintptr_t)call);
	return 0;
}

int treeparse_on_stack(size_t stack, uintptr_t call) {
	HANDLE t = (HANDLE)_beginthreadex(NULL, (unsigned)stack, treeparse_thread, (void *)call,
		STACK_SIZE_PARAM_IS_A_RESERVATION, NULL);
	if (t == NULL) {
		return errno != 0 ? errno : -1;
	}
	WaitForSingleObject(t, INFINITE);
	CloseHandle(t);
	return 0;
}

#else

#include <pthread.h>

static void *treeparse_thread(void *call) {
	treeparseCall((uintptr_t)call);
	return NULL;
}

int treeparse_on_stack(size_t stack, uintptr_t call) {
	pthread_attr_t attr;
	pthread_t t;
	int err = pthread_attr_init(&attr);
	if (err != 0) {
		return err;
	}
	err = pthread_attr_setstacksize(&attr, stack);
	if (err == 0) {
		err = pthread_create(&t, &attr, treeparse_thread, (void *)call);
	}
	pthread_attr_destroy(&attr);
	if (err != 0) {
		return err;
	}
	return pthread_join(t, NULL);
}

#endif
