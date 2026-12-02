# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.64'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.64/aviary_v1.0.64_darwin_arm64.tar.gz'
      sha256 '2e3f29759f3a613161c6c9c2d840307875121810e3845d0ef2a9215630c1d984'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.64/aviary_v1.0.64_darwin_amd64.tar.gz'
      sha256 '7a800262877085cac8245c012aae6f91ab21563caa5188a22070e661f4dec9a7'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.64/aviary_v1.0.64_linux_arm64.tar.gz'
      sha256 '561130b96b638d0393ceb1f6da2686bb037ecc87c3dc39e91057a1cda609fdec'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.64/aviary_v1.0.64_linux_amd64.tar.gz'
      sha256 'abb147632e6f985484bd1f6750441881d4966615ffd37c01c88816fe7acad392'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
