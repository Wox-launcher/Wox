#version 150

uniform vec2 viewport;
uniform vec2 density;
uniform vec4 shape;
uniform uint seed;
uniform vec4 ink;
out vec2 local;
flat out vec2 segment;
flat out vec4 pigment;
flat out float edge;

float sampleAt(uint i) {
    i ^= i >> 16u;
    i *= 0x7feb352du;
    i ^= i >> 15u;
    i *= 0x846ca68bu;
    i ^= i >> 16u;
    return float(i >> 8u) / 16777216.0;
}

void main() {
    // Emit a second copy on each crossed edge, including the far corner.
    // Degenerate duplicates are culled before fragment shading.
    uint id = uint(gl_InstanceID);
    uint n = seed + (id >> 2u) * 5u;
    vec2 center = vec2(sampleAt(n), sampleAt(n+1u)) * viewport;
    float angle = radians(shape.z + (2.0*sampleAt(n+2u)-1.0)*shape.w);
    segment = vec2(cos(angle), sin(angle)) * density * shape.y * (0.15+0.35*sampleAt(n+3u));
    float radius = 0.25 * (density.x+density.y) * shape.x;
    edge = max(0.5,radius)+0.5;
    pigment = ink;
    pigment.a *= (0.35+0.65*sampleAt(n+4u))*min(1.0,2.0*radius);
    vec2 extent = abs(segment)+vec2(edge);
    if ((id & 1u)!=0u) center.x += center.x<extent.x ? viewport.x : -viewport.x;
    if ((id & 2u)!=0u) center.y += center.y<extent.y ? viewport.y : -viewport.y;
    local = vec2((gl_VertexID&1)==0 ? -1.0:1.0, (gl_VertexID&2)==0 ? -1.0:1.0)*extent;
    gl_Position=vec4(2.0*(center+local)/viewport-1.0,0.0,1.0);
}
