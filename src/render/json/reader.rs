//! Reads a saved document for `shipnotes render`.

use serde::de::value::{MapDeserializer, SeqDeserializer};
use serde::de::{Deserialize, Deserializer, Error as _, IntoDeserializer, Unexpected, Visitor};
use serde::forward_to_deserialize_any;
use serde_json::Value;
use thiserror::Error;

use crate::notes::model::ReleaseNotes;

#[cfg(test)]
mod tests;

/// The major versions of shipnotes whose documents have the meaning that the model gives them.
const READABLE_MAJORS: [&str; 2] = ["1", "2"];

/// Why a text is not a document that this version can read. The caller knows where the text is from, and must name it.
#[derive(Debug, Error)]
pub enum ReadError {
    /// The text is not JSON, or its keys or values are not those of the notes.
    #[error("not a JSON document of shipnotes")]
    Invalid(#[from] serde_json::Error),
    /// Another major version can give the same key another meaning.
    #[error(
        "shipnotes {major} wrote it, but this version reads only documents of shipnotes {} (its $schema is {url})",
        READABLE_MAJORS.join(" and ")
    )]
    OtherVersion {
        /// The major version in the URL.
        major: String,
        /// The value of `$schema`.
        url: String,
    },
}

/// Reads the notes from the text of a document that [`render`](super::render) or shipnotes 1 wrote.
///
/// A missing key and `null` give the empty value, as in shipnotes 1, so that a user can edit the document with `jq`.
///
/// # Errors
///
/// Fails when the text is not one JSON object, has an unknown key or a wrong value, or when its `$schema` names a
/// version that is not readable.
pub fn read(text: &str) -> Result<ReleaseNotes, ReadError> {
    let mut document: Value = serde_json::from_str(text)?;
    let url = document.as_object_mut().and_then(|keys| keys.remove("$schema"));
    let url = String::deserialize(Item {
        key: "$schema".to_owned(),
        value: url.unwrap_or_default(),
    })?;
    if let Some(major) = pinned_major(&url).filter(|major| !READABLE_MAJORS.contains(major)) {
        return Err(ReadError::OtherVersion {
            major: major.to_owned(),
            url,
        });
    }
    let root = Item {
        key: String::new(),
        value: document,
    };
    Ok(ReleaseNotes::deserialize(root)?)
}

/// Returns the major version of the release tag in a schema URL. The URL of a development version has a branch there.
fn pinned_major(url: &str) -> Option<&str> {
    let is_number = |text: &str| !text.is_empty() && text.bytes().all(|digit| digit.is_ascii_digit());
    url.split('/').find_map(|part| {
        let (major, rest) = part.strip_prefix('v')?.split_once('.')?;
        let (minor, patch) = rest.split_once('.')?;
        let is_version = is_number(major) && is_number(minor) && patch.starts_with(|it: char| it.is_ascii_digit());
        is_version.then_some(major)
    })
}

/// A value in the document. It turns `null` into the empty value of the type that the model wants there, which `serde`
/// has no option for, and its errors name the keys that lead to the problem.
struct Item {
    /// The key or the index of the value. The document itself has none.
    key: String,
    /// The value.
    value: Value,
}

impl Item {
    /// Reads the value with `read`, or `empty` in the place of `null`.
    fn read<T>(
        self,
        empty: impl Into<Value>,
        read: impl FnOnce(Value) -> serde_json::Result<T>,
    ) -> serde_json::Result<T> {
        let value = if self.value.is_null() { empty.into() } else { self.value };
        read(value).map_err(|error| {
            if self.key.is_empty() {
                error
            } else {
                serde_json::Error::custom(format!("{}: {error}", self.key))
            }
        })
    }
}

impl IntoDeserializer<'_, serde_json::Error> for Item {
    type Deserializer = Self;

    fn into_deserializer(self) -> Self {
        self
    }
}

impl<'de> Deserializer<'de> for Item {
    type Error = serde_json::Error;

    fn deserialize_any<V: Visitor<'de>>(self, visitor: V) -> serde_json::Result<V::Value> {
        self.read(Value::Null, |value| value.deserialize_any(visitor))
    }

    fn deserialize_bool<V: Visitor<'de>>(self, visitor: V) -> serde_json::Result<V::Value> {
        self.read(false, |value| value.deserialize_bool(visitor))
    }

    fn deserialize_u64<V: Visitor<'de>>(self, visitor: V) -> serde_json::Result<V::Value> {
        self.read(0, |value| value.deserialize_u64(visitor))
    }

    fn deserialize_string<V: Visitor<'de>>(self, visitor: V) -> serde_json::Result<V::Value> {
        self.read("", |value| value.deserialize_string(visitor))
    }

    fn deserialize_enum<V: Visitor<'de>>(
        self,
        _: &'static str,
        _: &'static [&'static str],
        visitor: V,
    ) -> serde_json::Result<V::Value> {
        self.read("", |value| {
            visitor.visit_enum(String::deserialize(value)?.into_deserializer())
        })
    }

    fn deserialize_seq<V: Visitor<'de>>(self, visitor: V) -> serde_json::Result<V::Value> {
        self.read(Vec::<Value>::new(), |value| match value {
            Value::Array(values) => {
                let items = values.into_iter().enumerate().map(|(index, value)| Self {
                    key: index.to_string(),
                    value,
                });
                visitor.visit_seq(SeqDeserializer::new(items))
            }
            other => other.deserialize_any(visitor),
        })
    }

    fn deserialize_map<V: Visitor<'de>>(self, visitor: V) -> serde_json::Result<V::Value> {
        self.read(serde_json::Map::new(), |value| match value {
            Value::Object(values) => {
                let items = values
                    .into_iter()
                    .map(|(key, value)| (key.clone(), Self { key, value }));
                visitor.visit_map(MapDeserializer::new(items))
            }
            // `serde` would take the items of a list for the fields of a struct, in order.
            Value::Array(_) => Err(serde_json::Error::invalid_type(Unexpected::Seq, &visitor)),
            other => other.deserialize_any(visitor),
        })
    }

    fn deserialize_struct<V: Visitor<'de>>(
        self,
        _: &'static str,
        _: &'static [&'static str],
        visitor: V,
    ) -> serde_json::Result<V::Value> {
        self.deserialize_map(visitor)
    }

    forward_to_deserialize_any! {
        i8 i16 i32 i64 i128 u8 u16 u32 u128 f32 f64 char str bytes byte_buf option unit unit_struct newtype_struct
        tuple tuple_struct identifier ignored_any
    }
}
