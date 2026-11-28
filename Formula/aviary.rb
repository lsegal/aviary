# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.21'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.21/aviary_v1.0.21_darwin_arm64.tar.gz'
      sha256 '917bab244e85e7121cc4a5173cdb13f34234e3cf4b118081915c2ab49ff5e60b'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.21/aviary_v1.0.21_darwin_amd64.tar.gz'
      sha256 '2e993114d8f51c85fba709bcfa151538c68c909a9b86a5eb88a43dd705f0a8e4'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.21/aviary_v1.0.21_linux_arm64.tar.gz'
      sha256 'd49fe47a91032a051355172f02cac6b58ede96f65b3f1b113c11ac41f562b1fb'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.21/aviary_v1.0.21_linux_amd64.tar.gz'
      sha256 '3e0e015faddaba3a09424c71eb72cb80ff440f90bdb7b3d78c8868c68b32764c'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
