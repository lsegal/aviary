# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.311'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.311/aviary_v1.0.311_darwin_arm64.tar.gz'
      sha256 '34304a7e589dc4f94c14861165b19d53f7f1ef3c48b05023e13864076f602071'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.311/aviary_v1.0.311_darwin_amd64.tar.gz'
      sha256 'edefeaccbabe0402196db6d6667d57502d245ec334fc8dfd9ab55551338b4dfa'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.311/aviary_v1.0.311_linux_arm64.tar.gz'
      sha256 'bcb7a5eb0d856ec63addb971012b0e4febbf5208f11919994e7e20b77733bd31'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.311/aviary_v1.0.311_linux_amd64.tar.gz'
      sha256 '92931802d6bfa905724827f4f33b7bd56669152ed641fa7c070190381c6f279d'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
