# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.294'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.294/aviary_v1.0.294_darwin_arm64.tar.gz'
      sha256 'ad338325e6bfb74345c6757bed1bebb363082b94478c556b1dda3e71e67dc4f5'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.294/aviary_v1.0.294_darwin_amd64.tar.gz'
      sha256 '4a462db9047b618ceccc5fa28fef59a16aa826cee0f54526d681853bf0986175'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.294/aviary_v1.0.294_linux_arm64.tar.gz'
      sha256 '298877e8a545fcfe832f0645aff6304cf6f40deff10b794402df9a4ac7f8e7ad'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.294/aviary_v1.0.294_linux_amd64.tar.gz'
      sha256 '0a03972aaa8c0d6233c2c1bd3df32887f6aa4b9b6b4447e175d6b345f72f8b79'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
