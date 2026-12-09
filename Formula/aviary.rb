# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.128'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.128/aviary_v1.0.128_darwin_arm64.tar.gz'
      sha256 'c8c1c1d3b399fc70c1b9c7c4b0938f70788fef554be6012314739fdd21a948c2'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.128/aviary_v1.0.128_darwin_amd64.tar.gz'
      sha256 'fa9eb415a8a3518a7d9c1ec4f4e983325568b83be58e844436d1badbbf613a6b'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.128/aviary_v1.0.128_linux_arm64.tar.gz'
      sha256 'a49847261c316abe3dda105681606f5289696849555b85a7f38d133ee6691687'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.128/aviary_v1.0.128_linux_amd64.tar.gz'
      sha256 '9995961dbaab9f18051d64de687d226d1b1bcb3b946256a6e35070ef8ea55bd1'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
