# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.113'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.113/aviary_v1.0.113_darwin_arm64.tar.gz'
      sha256 'dfa669710d041de013d60de9e0d2de05122517458b048b756bd336e60830ca0c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.113/aviary_v1.0.113_darwin_amd64.tar.gz'
      sha256 '7372c6ced754cf26119d30bb11a0742ef04cad844d1bed20c67cea94008762ef'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.113/aviary_v1.0.113_linux_arm64.tar.gz'
      sha256 '5c482f15da3e7a5757ae3d511fe61fc084140c8d5e3f8fdb67fcfe3a79fde789'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.113/aviary_v1.0.113_linux_amd64.tar.gz'
      sha256 '16a10b933c4b2682836b7ccbf27eaa8650c0d7361c47d887e37a388fe22eae62'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
