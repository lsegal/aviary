# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.261'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.261/aviary_v1.0.261_darwin_arm64.tar.gz'
      sha256 '7227faa47a589707590bb50a88c72576674348e668e0071c1d4079e38c196fca'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.261/aviary_v1.0.261_darwin_amd64.tar.gz'
      sha256 '15a2d7256c9bbf65d17f39207e9ac44dcb2dfb4bddfdd1621760fe88f463906b'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.261/aviary_v1.0.261_linux_arm64.tar.gz'
      sha256 '00892942621ae5920793011477b4975f1cdc3d4a7063c4befb71211d0b093fa7'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.261/aviary_v1.0.261_linux_amd64.tar.gz'
      sha256 '0d4463568ea21f7844795a4950e307d92194516f725983734f4c8c04ac633d93'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
