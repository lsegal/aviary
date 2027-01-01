# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.366'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.366/aviary_v1.0.366_darwin_arm64.tar.gz'
      sha256 'e89522ac3094a3345bfac76f87bb628b4af2177b5049d67682518fc18abcc5b2'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.366/aviary_v1.0.366_darwin_amd64.tar.gz'
      sha256 '45ab69d8599a14ff8872d84cfa0483d4b24603ec3d61ba7f24ac0126a4789870'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.366/aviary_v1.0.366_linux_arm64.tar.gz'
      sha256 '3a2068e4ee6fc03c85ac9d6b17b43dcf44d652936bac2d84f42826107f2fd707'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.366/aviary_v1.0.366_linux_amd64.tar.gz'
      sha256 'f89c52f24b07c1ff818698212a0047b3fefa7f600b9098a43728529d96b519c2'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
