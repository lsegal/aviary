# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.169'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.169/aviary_v1.0.169_darwin_arm64.tar.gz'
      sha256 '3dec7139cbb7e94101bb1368f04a8344ae54738568d589288269cbc8a8579574'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.169/aviary_v1.0.169_darwin_amd64.tar.gz'
      sha256 'a43de6745a3683ab04238d9af64b7025991a1a13063ed8af44eb7eed3e271c72'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.169/aviary_v1.0.169_linux_arm64.tar.gz'
      sha256 'c7cdfabf08bfcd745afe1aac9227dc57957234d2dff9fd65877043ef18be640e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.169/aviary_v1.0.169_linux_amd64.tar.gz'
      sha256 'd489722a5138c7e6c6dcfff52e727355aae52fb913c1ed1b3fd49ce2f3413061'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
