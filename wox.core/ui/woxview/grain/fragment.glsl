#version 150
in vec2 local;
flat in vec2 segment;
flat in vec4 pigment;
flat in float edge;
out vec4 result;
void main() {
    float l2=dot(segment,segment);
    float t=l2==0.0 ? 0.0 : clamp(dot(local,segment)/l2,-1.0,1.0);
    float a=clamp(edge-length(local-t*segment),0.0,1.0)*pigment.a;
    result=vec4(pigment.rgb*a,a);
}
