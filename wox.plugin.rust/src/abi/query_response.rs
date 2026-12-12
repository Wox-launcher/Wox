use super::GuestResponse;
use crate::types::{QueryResponse, JSON_CHUNK_BYTES};
use std::io::{self, Write};

// A single result can hold a large SVG or preview. Poll by encoded bytes even
// when serde_json hands the writer a single fragment larger than the interval.
struct QueryWriter<F> {
    bytes: Vec<u8>,
    next_poll: usize,
    is_canceled: F,
}

impl<F: FnMut() -> bool> Write for QueryWriter<F> {
    fn write(&mut self, buf: &[u8]) -> io::Result<usize> {
        if self.bytes.len() == self.next_poll {
            if (self.is_canceled)() {
                // write_all retries Interrupted. Cancellation must unwind the serializer instead.
                return Err(io::ErrorKind::ConnectionAborted.into());
            }
            self.next_poll = self.bytes.len() + JSON_CHUNK_BYTES;
        }
        let n = buf.len().min(self.next_poll - self.bytes.len());
        self.bytes.extend_from_slice(&buf[..n]);
        Ok(n)
    }

    fn flush(&mut self) -> io::Result<()> {
        Ok(())
    }
}

// Discard partial JSON on cancellation, keeping the same empty response as a cooperative query.
pub(super) fn encode(
    response: &GuestResponse<QueryResponse>,
    is_canceled: impl FnMut() -> bool,
) -> serde_json::Result<Vec<u8>> {
    let mut writer = QueryWriter {
        bytes: Vec::new(),
        next_poll: 0,
        is_canceled,
    };
    match serde_json::to_writer(&mut writer, response) {
        Ok(()) if !(writer.is_canceled)() => return Ok(writer.bytes),
        Err(err) if err.io_error_kind() != Some(io::ErrorKind::ConnectionAborted) => {
            return Err(err)
        }
        _ => {}
    }
    serde_json::to_vec(&GuestResponse {
        result: Some(QueryResponse::default()),
        error: String::new(),
    })
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::types::{QueryResult, WoxImage};

    #[test]
    fn image_fragments_preserve_utf8_and_json_escaping_at_the_boundary() {
        let data = "a".repeat(JSON_CHUNK_BYTES - 1) + "💡雪\"\\\n";
        let image = WoxImage::svg(&data);
        let quoted = serde_json::to_string(&data).unwrap();
        assert_eq!(
            serde_json::to_string(&image).unwrap(),
            format!(r#"{{"ImageType":"svg","ImageData":{quoted}}}"#),
        );
    }

    #[test]
    fn large_svg_matches_the_original_wire_bytes_and_can_be_canceled_mid_string() {
        let svg = format!(
            r#"<svg><path d="{}"/><text>雪 &amp; 💡</text></svg>"#,
            "M0 1".repeat(JSON_CHUNK_BYTES)
        );
        let response = GuestResponse {
            result: Some(QueryResponse::from_results(vec![QueryResult::new(
                "icon\n\"1\"",
            )
            .with_icon(WoxImage::svg(svg))])),
            error: String::new(),
        };
        let expected = serde_json::to_vec(&response).unwrap();
        let mut polls = 0;
        let live = encode(&response, || {
            polls += 1;
            false
        })
        .unwrap();
        assert_eq!(live, expected);
        assert_eq!(polls, live.len().div_ceil(JSON_CHUNK_BYTES) + 1);

        let empty = serde_json::to_vec(&GuestResponse {
            result: Some(QueryResponse::default()),
            error: String::new(),
        })
        .unwrap();
        for cancel_at in [1, 3, polls] {
            let mut seen = 0;
            let canceled = encode(&response, || {
                seen += 1;
                seen == cancel_at
            })
            .unwrap();
            assert_eq!(seen, cancel_at);
            assert_eq!(canceled, empty);
        }
    }
}
