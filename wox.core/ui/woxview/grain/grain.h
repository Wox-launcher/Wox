#pragma once
#include <stdint.h>
typedef struct {
 uint32_t seed;
 int count;
 float shape[4],rgba[4];
} WoxGrainLayer;
int wox_grain(int w,int h,float sx,float sy,WoxGrainLayer *layers,int count,const char *vertex,const char *fragment,uint8_t *out);
