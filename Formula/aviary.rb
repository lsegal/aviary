# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.272'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.272/aviary_v1.0.272_darwin_arm64.tar.gz'
      sha256 '6458e8325d3f31675afd2ed8a9815f9c3601ac63f7d7005382e639f0e0e5b2cf'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.272/aviary_v1.0.272_darwin_amd64.tar.gz'
      sha256 '77a43603f4b2dd1ad75f50922d4685d9246af382af4364bf96073bb44bb53cd1'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.272/aviary_v1.0.272_linux_arm64.tar.gz'
      sha256 '43e2f376106e83583323169a94bc041f66b3f5ca7fc66887d33483bc50d1928c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.272/aviary_v1.0.272_linux_amd64.tar.gz'
      sha256 'e4254552229b50266f23ddb7644187cd1f0de429aa38d312a59684de68970d0d'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
