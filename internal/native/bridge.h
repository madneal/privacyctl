#ifndef PRIVACYCTL_NATIVE_H
#define PRIVACYCTL_NATIVE_H

#include <stdlib.h>

typedef struct native_document native_document;
typedef struct {
    int width, height;
    double point_width, point_height;
} page_info;

const char *native_open(const char *path, int is_pdf, native_document **out, int *count);
void native_close(native_document *doc);
const char *native_page_info(native_document *doc, int index, int dpi, page_info *info);
const char *native_draw(native_document *doc, int index, page_info info, unsigned char *rgba);
const char *native_detect(const unsigned char *rgba, int width, int height, int stride, char **out_json);

#endif
