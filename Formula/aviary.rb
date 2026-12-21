# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.273'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.273/aviary_v1.0.273_darwin_arm64.tar.gz'
      sha256 'b1a16c4c970364797276d1aee7dd77d03c55f56ff2a20cfa09380838a02a7ac8'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.273/aviary_v1.0.273_darwin_amd64.tar.gz'
      sha256 'b21540d422dd4f5ab785109379dfedb585d4e458969d05f1ae6bf40005c8d9b0'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.273/aviary_v1.0.273_linux_arm64.tar.gz'
      sha256 '9abd7acd7ab9f857142abb29019bdf268584be3b14241bd6aa8901ca0af61cc8'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.273/aviary_v1.0.273_linux_amd64.tar.gz'
      sha256 '6e695b2f344b2799023b61d954d96747bf0761a818afda7d269cba50ebafab87'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
